package dataformats

import (
	"archive/tar"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"pimtrace"
	"pimtrace/fsys"
)

func ReadTarFile[T any](fType string, fName string, next Next[T], globs []string, ops ...any) (res []T, err error) {
	fs := fsys.NewOSFS()
	for _, op := range ops {
		if o, ok := op.(fsys.FS); ok {
			fs = o
		}
	}
	f, err := fs.OpenFile(fName, os.O_RDONLY, 0644)
	if err != nil {
		return nil, fmt.Errorf("reading %s %s: %w", fType, fName, err)
	}
	defer func() {
		if cerr := f.Close(); cerr != nil {
			if err == nil {
				err = fmt.Errorf("closing file %s: %w", fName, cerr)
			} else {
				log.Printf("Error closing file: %s: %s", fName, cerr)
			}
		}
	}()
	ff, closers, err := ReaderStreamMapperOptionProcessor(f, ops)
	defer func() {
		for i := range closers {
			fc := closers[len(closers)-i-1]
			if cerr := fc.Close(); cerr != nil {
				if err == nil {
					err = fmt.Errorf("closing ReaderStreamMapper: %w", cerr)
				} else {
					log.Printf("error closing ReaderStreamMapper: %s", cerr)
				}
			}
		}
	}()
	if err != nil {
		return nil, err
	}
	return ReadTarStream(ff, fType, fName, next, globs, FilterSemanticOptions(ops)...)
}

func ReadTarStream[T any](f io.Reader, fType string, fName string, next Next[T], globs []string, ops ...any) (res []T, err error) {
	ff, closers, err := ReaderStreamMapperOptionProcessor(f, ops)
	defer func() {
		for i := range closers {
			fc := closers[len(closers)-i-1]
			if cerr := fc.Close(); cerr != nil {
				if err == nil {
					err = fmt.Errorf("closing ReaderStreamMapper: %w", cerr)
				} else {
					log.Printf("error closing ReaderStreamMapper: %s", cerr)
				}
			}
		}
	}()
	if err != nil {
		return nil, err
	}
	semanticOps := FilterSemanticOptions(ops)
	t := tar.NewReader(ff)
	var ta []T
	var allRecords []pimtrace.SkippedRecord
	totalSkipped := 0
	for {
		ht, err := t.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("tar %s: %w", fName, err)
		}
		_, fFilename := filepath.Split(ht.Name)
		m := false
		for _, g := range globs {
			if ok, err := filepath.Match(g, fFilename); ok {
				m = true
			} else if err != nil {
				return nil, fmt.Errorf("filepath match %#v: %w", g, err)
			}
		}
		if !m {
			continue
		}
		taa, err := next(t, fType, ht.Name, semanticOps...)
		if err != nil && !errors.Is(err, io.EOF) {
			var partial *pimtrace.PartialResultError
			if errors.As(err, &partial) {
				ta = append(ta, taa...)
				if partial.Skipped > 0 {
					totalSkipped += partial.Skipped
				} else {
					totalSkipped += len(partial.Records)
				}
				if len(partial.Records) > 0 {
					for _, rec := range partial.Records {
						if rec.Source == "" {
							rec.Source = fName
						} else if fName != "" && rec.Source != fName {
							if rec.Member == "" {
								rec.Member = rec.Source
							}
							rec.Source = fName
						}
						if rec.Member == "" {
							rec.Member = ht.Name
						}
						allRecords = append(allRecords, rec)
					}
				} else {
					allRecords = append(allRecords, pimtrace.SkippedRecord{
						Source: fName,
						Member: ht.Name,
						Err:    partial,
					})
				}
				continue
			}
			return nil, fmt.Errorf("tar %s (%s): %w", fName, ht.Name, err)
		}
		ta = append(ta, taa...)
	}
	if totalSkipped > 0 || len(allRecords) > 0 {
		return ta, &pimtrace.PartialResultError{
			Skipped: totalSkipped,
			Message: fmt.Sprintf("best-effort: skipped unreadable records in archive %s", fName),
			Records: allRecords,
		}
	}
	return ta, nil
}
