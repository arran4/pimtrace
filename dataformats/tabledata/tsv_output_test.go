package tabledata

import (
	"bytes"
	"errors"
	"io"
	"pimtrace"
	"testing"
)

type tsvFailWriter struct{ err error }

func (w *tsvFailWriter) Write(p []byte) (int, error) { return 0, w.err }

type tsvShortWriter struct{}

func (w *tsvShortWriter) Write(p []byte) (int, error) {
	if len(p) <= 1 {
		return len(p), nil
	}
	return len(p) - 1, nil
}

func TestWriteTSV(t *testing.T) {
	t.Run("preserves duplicate headers, Unicode, quotes, empty values, and escapes special chars", func(t *testing.T) {
		data := Data{
			&Row{
				ColumnNames: []string{"Name", "Note", "Note", "Empty", "Unicode"},
				Row: []pimtrace.Value{
					pimtrace.SimpleStringValue(`Alice "A"`),
					pimtrace.SimpleStringValue("tab\there"),
					pimtrace.SimpleStringValue("line1\nline2\r\\end"),
					pimtrace.SimpleStringValue(""),
					pimtrace.SimpleStringValue("café ☕"),
				},
			},
		}

		var buf bytes.Buffer
		if err := data.WriteTSVStream(&buf, "out.tsv"); err != nil {
			t.Fatalf("WriteTSVStream: %v", err)
		}

		want := "Name\tNote\tNote\tEmpty\tUnicode\n" +
			"Alice \"A\"\ttab\\there\tline1\\nline2\\r\\\\end\t\tcafé ☕\n"
		if buf.String() != want {
			t.Errorf("TSV output mismatch:\ngot:  %q\nwant: %q", buf.String(), want)
		}
	})

	t.Run("empty result produces empty output", func(t *testing.T) {
		var buf bytes.Buffer
		if err := (Data{}).WriteTSVStream(&buf, "empty.tsv"); err != nil {
			t.Fatal(err)
		}
		if buf.Len() != 0 {
			t.Errorf("expected empty TSV, got %q", buf.String())
		}
	})

	t.Run("propagates writer and short-write errors", func(t *testing.T) {
		data := Data{
			&Row{
				ColumnNames: []string{"A"},
				Row:         []pimtrace.Value{pimtrace.SimpleStringValue("value")},
			},
		}
		wantErr := errors.New("tsv disk full")
		if err := data.WriteTSVStream(&tsvFailWriter{err: wantErr}, "-"); !errors.Is(err, wantErr) {
			t.Errorf("expected wantErr, got %v", err)
		}
		if err := data.WriteTSVStream(&tsvShortWriter{}, "-"); !errors.Is(err, io.ErrShortWrite) {
			t.Errorf("expected io.ErrShortWrite, got %v", err)
		}
	})
}
