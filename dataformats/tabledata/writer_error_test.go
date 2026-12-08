package tabledata

import (
	"bytes"
	"errors"
	"io"
	"pimtrace"
	"strings"
	"testing"
)

type failingWriter struct {
	err error
}

func (w *failingWriter) Write(p []byte) (int, error) {
	return 0, w.err
}

type shortWriter struct {
	limit int
}

func (w *shortWriter) Write(p []byte) (int, error) {
	if len(p) <= w.limit {
		return len(p), nil
	}
	return w.limit, nil
}

func TestWriteTableStream_PropagatesWriterAndShortWriteErrors(t *testing.T) {
	headers := map[string]int{"Name": 0, "Amount": 1}
	data := Data{
		&Row{Headers: headers, Row: []pimtrace.Value{pimtrace.SimpleStringValue("Coffee"), pimtrace.SimpleStringValue("5")}},
	}

	t.Run("explicit writer error propagates via errors.Is", func(t *testing.T) {
		wantErr := errors.New("broken destination")
		err := data.WriteTableStream(&failingWriter{err: wantErr}, "out.txt")
		if !errors.Is(err, wantErr) {
			t.Fatalf("expected errors.Is(err, wantErr), got %v", err)
		}
	})

	t.Run("short write with nil error propagates io.ErrShortWrite", func(t *testing.T) {
		err := data.WriteTableStream(&shortWriter{limit: 1}, "out.txt")
		if !errors.Is(err, io.ErrShortWrite) {
			t.Fatalf("expected io.ErrShortWrite, got %v", err)
		}
	})

	t.Run("successful formatting parity preserved", func(t *testing.T) {
		var buf bytes.Buffer
		if err := data.WriteTableStream(&buf, "out.txt"); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		out := buf.String()
		if !strings.Contains(out, "NAME") || !strings.Contains(out, "Coffee") {
			t.Errorf("unexpected table formatting: %s", out)
		}
	})
}
