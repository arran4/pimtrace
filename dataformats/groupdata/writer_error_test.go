package groupdata

import (
	"errors"
	"io"
	"pimtrace"
	"testing"
)

type failingWriter struct{ err error }

func (w *failingWriter) Write(p []byte) (int, error) { return 0, w.err }

type shortWriter struct{}

func (w *shortWriter) Write(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	return len(p) - 1, nil
}

func TestGroupData_WriteTableStream_ErrorPropagation(t *testing.T) {
	data := Data{
		&Row{
			Headers: map[string]int{"Category": 0, "Count": 1},
			Row:     []pimtrace.Value{pimtrace.SimpleStringValue("Food"), pimtrace.SimpleIntegerValue(2)},
		},
	}

	wantErr := errors.New("group write failure")
	if err := data.WriteTableStream(&failingWriter{err: wantErr}, "group.txt"); !errors.Is(err, wantErr) {
		t.Fatalf("expected wantErr, got %v", err)
	}
	if err := data.WriteTableStream(&shortWriter{}, "group.txt"); !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("expected io.ErrShortWrite, got %v", err)
	}
}
