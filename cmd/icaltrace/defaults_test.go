package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"pimtrace"
	"pimtrace/cmd/shared"
	"strings"
	"testing"
)

func TestICalTrace_DefaultsAndInference(t *testing.T) {
	tmpDir := t.TempDir()
	icsPath := filepath.Join(tmpDir, "events.ICAL")
	if err := os.WriteFile(icsPath, []byte("BEGIN:VCALENDAR\r\nVERSION:2.0\r\nBEGIN:VEVENT\r\nUID:u1\r\nSUMMARY:Sync\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"), 0644); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	code := shared.Run(&shared.Config{
		Stdout:              &stdout,
		Stderr:              &stderr,
		Stdin:               strings.NewReader(""),
		Args:                []string{"-input", icsPath, "-output-type", "csv", "into", "table", "p.SUMMARY"},
		Name:                "icaltrace",
		PrintQueryHelp:      PrintQueryHelp,
		InputHandler:        InputHandler,
		InferInputType:      inferICalInputType,
		SupportedInputTypes: icalSupportedInputTypes,
		OutputHandler: func(data pimtrace.Data, outputType string, outputFile string, w io.Writer) error {
			return OutputHandler(data, outputType, outputFile, w)
		},
	})
	if code != 0 || !strings.Contains(stdout.String(), "Sync") {
		t.Fatalf("ical defaults failed: code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
}
