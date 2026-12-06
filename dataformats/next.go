package dataformats

import (
	"fmt"
	"io"
	"os"
	"pimtrace"
	"pimtrace/fsys"
)

type Next[T any] func(f io.Reader, fType string, fName string, ops ...any) ([]T, error)

func ReadFile[T any](fType string, fName string, next Next[T], ops ...any) (res []T, err error) {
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
			var fatal bool
			fatal, err = CombineCloserError(err, cerr, fmt.Sprintf("closing file %s", fName))
			if fatal {
				res = nil
			}
		}
	}()
	ff, closers, err := ReaderStreamMapperOptionProcessor(f, ops)
	defer func() {
		for i := range closers {
			fc := closers[len(closers)-i-1]
			if cerr := fc.Close(); cerr != nil {
				var fatal bool
				fatal, err = CombineCloserError(err, cerr, "closing ReaderStreamMapper")
				if fatal {
					res = nil
				}
			}
		}
	}()
	if err != nil {
		return nil, err
	}
	return next(ff, fType, fName, FilterSemanticOptions(ops)...)
}
