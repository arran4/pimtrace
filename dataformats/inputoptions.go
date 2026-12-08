package dataformats

import (
	"compress/bzip2"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"log"
	"pimtrace"
	"pimtrace/fsys"
	"time"
)

type ReaderStreamMapper func(io.Reader) (io.Reader, error)

// StrictMode controls whether record-level parse failures abort immediately (true)
// or are skipped and reported as a PartialResultError (false, default).
type StrictMode bool

// IsStrict reports whether strict input parsing was requested via ops.
func IsStrict(ops []any) bool {
	for _, op := range ops {
		switch v := op.(type) {
		case StrictMode:
			if v {
				return true
			}
		case string:
			if v == "strict" {
				return true
			}
		}
	}
	return false
}

// FilterSemanticOptions returns only non-stream-transforming policy options from ops
// so nested readers (ReadFile, ReadTarStream, member parsers) do not re-apply
// decompression or progress stream wrappers multiple times.
func FilterSemanticOptions(ops []any) []any {
	var semantic []any
	for _, op := range ops {
		switch v := op.(type) {
		case StrictMode:
			semantic = append(semantic, v)
		case pimtrace.IncludeGenericComponents, pimtrace.StrictGenericComponents, *pimtrace.DiagnosticCollector, pimtrace.CollisionPolicy, pimtrace.SemanticStreamOption:
			semantic = append(semantic, v)
		case string:
			if v == "strict" {
				semantic = append(semantic, v)
			}
		}
	}
	return semantic
}

// CombineCloserError merges a closer/decompression failure into any earlier error.
// Closer failures are always fatal: when the earlier error was only a PartialResultError,
// the returned error intentionally does NOT wrap the PartialResultError so callers checking
// errors.As(..., **PartialResultError) do not downgrade a fatal I/O/corruption error to partial success,
// while preserving closerErr via errors.Is and retaining partial diagnostic text.
func CombineCloserError(existing error, closerErr error, context string) (fatal bool, combined error) {
	if closerErr == nil {
		return false, existing
	}
	wrapped := fmt.Errorf("%s: %w", context, closerErr)
	if existing == nil {
		return true, wrapped
	}
	var partial *pimtrace.PartialResultError
	if errors.As(existing, &partial) {
		return true, fmt.Errorf("%s (after %s): %w", context, existing.Error(), closerErr)
	}
	return true, errors.Join(existing, wrapped)
}

type verifyingGzipReader struct {
	gz      *gzip.Reader
	eofSeen bool
	readErr error
}

func (r *verifyingGzipReader) Read(p []byte) (int, error) {
	n, err := r.gz.Read(p)
	if err == io.EOF {
		r.eofSeen = true
	} else if err != nil {
		r.readErr = err
	}
	return n, err
}

func (r *verifyingGzipReader) Close() error {
	if r.readErr != nil {
		_ = r.gz.Close()
		return r.readErr
	}
	var drainErr error
	if !r.eofSeen {
		_, drainErr = io.Copy(io.Discard, r.gz)
	}
	closeErr := r.gz.Close()
	if drainErr != nil {
		return drainErr
	}
	return closeErr
}

var Gzip ReaderStreamMapper = fgzip

func fgzip(reader io.Reader) (io.Reader, error) {
	gz, err := gzip.NewReader(reader)
	if err != nil {
		return nil, err
	}
	return &verifyingGzipReader{gz: gz}, nil
}

var Bzip2 ReaderStreamMapper = fbzip2

func fbzip2(reader io.Reader) (io.Reader, error) {
	return bzip2.NewReader(reader), nil
}

type CloseOverwriter struct {
	NewClose func() error
	NewRead  func(p []byte) (n int, err error)
}

func (c *CloseOverwriter) Read(p []byte) (n int, err error) {
	return c.NewRead(p)
}

func (c *CloseOverwriter) Close() error {
	return c.NewClose()
}

var _ io.ReadCloser = (*CloseOverwriter)(nil)

func NewProgressor() ReaderStreamMapper {
	return func(reader io.Reader) (io.Reader, error) {
		seeker, ok := reader.(io.Seeker)
		var position = -1
		var progress = -1
		var lastProgress = -1
		var lastDuration time.Duration = 0
		var end = -1
		start := time.Now()
		if ok {
			n, err := seeker.Seek(0, io.SeekCurrent)
			if err != nil {
				log.Printf("Error with Progressor: %s", err)
				ok = false
			}
			position = int(n)
			n, err = seeker.Seek(0, io.SeekEnd)
			if err != nil {
				log.Printf("Error with Progressor: %s", err)
				ok = false
			}
			end = int(n)
			_, err = seeker.Seek(int64(position), io.SeekStart)
			if err != nil {
				log.Printf("Error with Progressor: %s", err)
				ok = false
			}
		}
		return &CloseOverwriter{
			NewClose: func() error {
				if !ok {
					return nil
				}
				now := time.Now()
				duration := now.Sub(start)
				log.Printf("Done %d of %d in %s", position, end, duration)
				return nil
			},
			NewRead: func(p []byte) (n int, err error) {
				n, err = reader.Read(p)
				if !ok {
					return
				}
				position += n
				pct := (position * 100) / end
				if pct != progress {
					progress = pct
					now := time.Now()
					var duration time.Duration
					var estimate time.Duration
					if progress > 0 {
						duration = now.Sub(start)
						estimate = (100 * duration) / time.Duration(progress)
					}
					if duration-lastDuration > 2*time.Second || progress-lastProgress > 25 {
						log.Printf("%d%%; bytes: %d/%d; duration: %s / %s", progress, position, end, duration, estimate)
						lastProgress = progress
						lastDuration = duration
					}
				}
				return
			},
		}, nil
	}
}

func ReaderStreamMapperOptionProcessor(f io.Reader, ops []any) (io.Reader, []io.Closer, error) {
	var ff = f
	var closers []io.Closer
	for i, op := range ops {
		switch op := op.(type) {
		case ReaderStreamMapper:
			var err error
			ff, err = op(ff)
			if err != nil {
				return nil, nil, fmt.Errorf("with ReaderStreamMapper option %d: %w", i, err)
			}
			if fc, ok := ff.(io.Closer); ok {
				closers = append(closers, fc)
			}
		case fsys.FS:
			// File systems are processed elsewhere, ignore them here
		case io.Reader:
			// Injected stdin
		case io.Writer:
			// Injected stdout/stderr
		case StrictMode:
			// Semantic parsing policy handled by readers
		case pimtrace.IncludeGenericComponents, pimtrace.StrictGenericComponents, *pimtrace.DiagnosticCollector, pimtrace.CollisionPolicy, pimtrace.SemanticStreamOption:
			// Semantic column collision policy handled by table/group readers
		case string:
			// "progressor" flag passing; "strict" handled by readers
			switch op {
			case "progressor":
				var err error
				ff, err = NewProgressor()(ff)
				if err != nil {
					return nil, nil, fmt.Errorf("with ReaderStreamMapper option %d: %w", i, err)
				}
				if fc, ok := ff.(io.Closer); ok {
					closers = append(closers, fc)
				}
			case "strict":
				// Handled by record readers
			default:
				return nil, closers, fmt.Errorf("unknown string option: %q", op)
			}
		default:
			return nil, closers, fmt.Errorf("unknown option: %T %v", op, op)
		}
	}
	return ff, closers, nil
}
