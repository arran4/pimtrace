package dataformats

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"pimtrace"
	"pimtrace/fsys/fsystest"
	"strings"
	"testing"
	"testing/fstest"
)

func buildTestTar(t *testing.T, gzipped bool, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	var w io.Writer = &buf
	var gw *gzip.Writer
	if gzipped {
		gw = gzip.NewWriter(&buf)
		w = gw
	}
	tw := tar.NewWriter(w)
	for name, content := range files {
		hdr := &tar.Header{
			Name: name,
			Mode: 0600,
			Size: int64(len(content)),
		}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatalf("WriteHeader(%s): %v", name, err)
		}
		if _, err := tw.Write([]byte(content)); err != nil {
			t.Fatalf("Write(%s): %v", name, err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatalf("tar Close: %v", err)
	}
	if gw != nil {
		if err := gw.Close(); err != nil {
			t.Fatalf("gzip Close: %v", err)
		}
	}
	return buf.Bytes()
}

func TestReadTarStream_StrictAndBestEffort(t *testing.T) {
	tarBytes := buildTestTar(t, false, map[string]string{
		"01-valid.txt":   "valid content",
		"02-invalid.txt": "invalid content",
		"03-bad2.txt":    "second invalid",
		"04-valid2.txt":  "valid content 2",
	})
	errMember1 := errors.New("bad mime in 02")
	errMember2 := errors.New("bad mime in 03")

	mockNext := func(f io.Reader, fType string, fName string, ops ...any) ([]string, error) {
		if IsStrict(ops) {
			if strings.Contains(fName, "invalid") || strings.Contains(fName, "bad2") {
				return nil, errors.New("strict error parsing " + fName)
			}
		}
		switch fName {
		case "02-invalid.txt":
			return nil, &pimtrace.PartialResultError{
				Skipped: 1,
				Message: "skipped in " + fName,
				Records: []pimtrace.SkippedRecord{{Source: fName, Ordinal: 2, Err: errMember1}},
			}
		case "03-bad2.txt":
			return nil, &pimtrace.PartialResultError{
				Skipped: 1,
				Message: "skipped in " + fName,
				Records: []pimtrace.SkippedRecord{{Source: fName, Ordinal: 5, Err: errMember2}},
			}
		default:
			return []string{"parsed " + fName}, nil
		}
	}

	t.Run("best-effort aggregates multiple malformed members and causes", func(t *testing.T) {
		r := bytes.NewReader(tarBytes)
		res, err := ReadTarStream(r, "mock", "bundle.tar", mockNext, []string{"*"})
		var partial *pimtrace.PartialResultError
		if !errors.As(err, &partial) {
			t.Fatalf("expected PartialResultError, got %v", err)
		}
		if len(res) != 2 {
			t.Fatalf("expected 2 valid items, got %v", res)
		}
		if partial.Skipped != 2 {
			t.Errorf("expected Skipped=2, got %d", partial.Skipped)
		}
		if !errors.Is(err, errMember1) || !errors.Is(err, errMember2) {
			t.Errorf("expected both underlying errors preserved via errors.Is, got: %v", err)
		}
		msg := err.Error()
		if !strings.Contains(msg, "02-invalid.txt") || !strings.Contains(msg, "03-bad2.txt") {
			t.Errorf("expected error string to retain all member contexts, got: %s", msg)
		}
	})

	t.Run("strict mode propagates through ReadTarFile without reapplying gzip", func(t *testing.T) {
		gzBytes := buildTestTar(t, true, map[string]string{
			"01-valid.txt":   "valid content",
			"02-invalid.txt": "invalid content",
		})
		mockFS := fsystest.MapFSAdapter{
			MapFS: fstest.MapFS{
				"bundle.tar.gz": &fstest.MapFile{Data: gzBytes},
			},
		}
		var sawGzipTwice bool
		checkNext := func(f io.Reader, fType string, fName string, ops ...any) ([]string, error) {
			for _, op := range ops {
				if _, ok := op.(ReaderStreamMapper); ok {
					sawGzipTwice = true
				}
			}
			return mockNext(f, fType, fName, ops...)
		}
		_, err := ReadTarFile("mock", "bundle.tar.gz", checkNext, []string{"*"}, mockFS, Gzip, StrictMode(true))
		if err == nil {
			t.Fatalf("expected strict error from ReadTarFile, got nil")
		}
		if sawGzipTwice {
			t.Errorf("ReaderStreamMapper was erroneously passed down to archive member reader")
		}
		if !strings.Contains(err.Error(), "strict error parsing 02-invalid.txt") {
			t.Errorf("unexpected strict error: %v", err)
		}
	})

	t.Run("corrupt tar returns hard error not PartialResultError", func(t *testing.T) {
		_, err := ReadTarStream(strings.NewReader("not-a-valid-tar-header"), "mock", "corrupt.tar", mockNext, []string{"*"})
		if err == nil {
			t.Fatalf("expected error for corrupt tar")
		}
		var partial *pimtrace.PartialResultError
		if errors.As(err, &partial) {
			t.Fatalf("corrupt tar must not be downgraded to PartialResultError: %v", err)
		}
	})

	t.Run("corrupt gzip trailer after partial tar member becomes fatal hard error", func(t *testing.T) {
		gzBytes := buildTestTar(t, true, map[string]string{
			"01-valid.txt":   "valid content",
			"02-invalid.txt": "invalid content",
		})
		// Flip bits in the 8-byte gzip CRC32/ISIZE trailer (beyond tar EOF zero blocks)
		corruptTrailer := append([]byte(nil), gzBytes...)
		corruptTrailer[len(corruptTrailer)-6] ^= 0xFF

		mockFS := fsystest.MapFSAdapter{
			MapFS: fstest.MapFS{
				"badtrailer.tar.gz": &fstest.MapFile{Data: corruptTrailer},
			},
		}
		res, err := ReadTarFile("mock", "badtrailer.tar.gz", mockNext, []string{"*"}, mockFS, Gzip)
		if err == nil {
			t.Fatalf("expected fatal gzip trailer error, got nil")
		}
		var partial *pimtrace.PartialResultError
		if errors.As(err, &partial) {
			t.Fatalf("corrupt gzip trailer combined with PartialResultError must remain fatal, not PartialResultError: %v", err)
		}
		if res != nil {
			t.Fatalf("expected nil result on fatal gzip trailer failure, got %v", res)
		}
	})

	t.Run("truncated gzip stream becomes fatal hard error", func(t *testing.T) {
		gzBytes := buildTestTar(t, true, map[string]string{
			"01-valid.txt": "valid content",
		})
		truncated := gzBytes[:len(gzBytes)-4]
		res, err := ReadTarStream(bytes.NewReader(truncated), "mock", "trunc.tar.gz", mockNext, []string{"*"}, Gzip)
		if err == nil {
			t.Fatalf("expected truncated gzip error, got nil")
		}
		var partial *pimtrace.PartialResultError
		if errors.As(err, &partial) {
			t.Fatalf("truncated gzip must not downgrade to PartialResultError: %v", err)
		}
		if res != nil {
			t.Fatalf("expected nil result on truncated gzip, got %v", res)
		}
	})

	t.Run("failing closer combined with PartialResultError remains fatal and preserves closer cause", func(t *testing.T) {
		errClose := errors.New("disk close failed")
		failMapper := ReaderStreamMapper(func(r io.Reader) (io.Reader, error) {
			return &CloseOverwriter{
				NewRead:  r.Read,
				NewClose: func() error { return errClose },
			}, nil
		})
		res, err := ReadTarStream(bytes.NewReader(tarBytes), "mock", "closefail.tar", mockNext, []string{"*"}, failMapper)
		if err == nil {
			t.Fatalf("expected fatal closer error, got nil")
		}
		var partial *pimtrace.PartialResultError
		if errors.As(err, &partial) {
			t.Fatalf("closer failure must NOT leave PartialResultError matchable via errors.As: %v", err)
		}
		if !errors.Is(err, errClose) {
			t.Fatalf("expected errors.Is(err, errClose), got %v", err)
		}
		if res != nil {
			t.Fatalf("expected nil result on closer failure, got %v", res)
		}
	})
}
