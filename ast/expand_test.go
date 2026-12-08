package ast_test

import (
	"errors"
	"io"
	"pimtrace"
	"pimtrace/ast"
	"pimtrace/dataformats/tabledata"
	"testing"
)

type failingTableWriter struct {
	err error
}

func (w failingTableWriter) Write(p []byte) (int, error) {
	return 0, w.err
}

type shortTableWriter struct{}

func (w shortTableWriter) Write(p []byte) (int, error) {
	if len(p) > 0 {
		return len(p) - 1, nil
	}
	return 0, nil
}

func TestExpandedData_WriteTableStream_PropagatesErrors(t *testing.T) {
	parent := &tabledata.Row{
		ColumnNames: []string{"Name"},
		Row:         []pimtrace.Value{pimtrace.SimpleStringValue("Alice")},
	}
	ed := ast.ExpandedData{
		&ast.ExpandedEntry{
			Parent:     parent,
			Child:      pimtrace.SimpleStringValue("item-1"),
			ChildIndex: 0,
		},
	}

	wantErr := errors.New("broken table pipe")
	if err := ed.WriteTableStream(failingTableWriter{err: wantErr}, "-"); !errors.Is(err, wantErr) {
		t.Fatalf("WriteTableStream(failingTableWriter) err = %v, want %v", err, wantErr)
	}

	if err := ed.WriteTableStream(shortTableWriter{}, "-"); !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("WriteTableStream(shortTableWriter) err = %v, want io.ErrShortWrite", err)
	}
}

func TestExpandTransformer_PreferredOutputFormat(t *testing.T) {
	exp := &ast.ExpandTransformer{}
	if got := exp.PreferredOutputFormat(); got != "table" {
		t.Fatalf("PreferredOutputFormat() = %q, want %q", got, "table")
	}
}
