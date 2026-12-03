package icaldata

import (
	"errors"
	ics "github.com/arran4/golang-ical"
	"io"
	"testing"
)

type tableFailWriter struct{ err error }

func (w *tableFailWriter) Write(p []byte) (int, error) { return 0, w.err }

type tableShortWriter struct{}

func (w *tableShortWriter) Write(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	return len(p) - 1, nil
}

func TestICalData_WriteTableStream_ErrorPropagation(t *testing.T) {
	ev := ics.NewEvent("evt-1")
	ev.SetSummary("Meeting")
	data := Data{
		&ICalWithSource{
			Component:     ev,
			ComponentBase: &ev.ComponentBase,
			Header:        map[string]int{"SUMMARY": 0},
		},
	}

	wantErr := errors.New("ical table write failed")
	if err := data.WriteTableStream(&tableFailWriter{err: wantErr}, "ical.txt"); !errors.Is(err, wantErr) {
		t.Fatalf("expected wantErr, got %v", err)
	}
	if err := data.WriteTableStream(&tableShortWriter{}, "ical.txt"); !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("expected io.ErrShortWrite, got %v", err)
	}
}
