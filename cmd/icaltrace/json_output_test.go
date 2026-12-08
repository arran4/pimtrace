package main

import (
	"bytes"
	"io"
	"pimtrace"
	"pimtrace/cmd/shared"
	"strings"
	"testing"
)

func TestCLI_ICalProjectedJSONAndUnprojectedError(t *testing.T) {
	ics := "BEGIN:VCALENDAR\nVERSION:2.0\nPRODID:-//Test//EN\nBEGIN:VEVENT\nUID:e1\nDTSTART:20240101T100000Z\nSUMMARY:Sync\nEND:VEVENT\nEND:VCALENDAR\n"

	run := func(args ...string) (int, string, string) {
		var stdout, stderr bytes.Buffer
		code := shared.Run(&shared.Config{
			Stdout:       &stdout,
			Stderr:       &stderr,
			Stdin:        strings.NewReader(ics),
			Args:         args,
			Name:         "icaltrace",
			InputHandler: InputHandler,
			OutputHandler: func(data pimtrace.Data, outputType string, outputFile string, out io.Writer) error {
				return OutputHandler(data, outputType, outputFile, out)
			},
		})
		return code, stdout.String(), stderr.String()
	}

	code, stdout, stderr := run("-parser", "basic", "-input", "-", "-input-type", "ical", "-output-type", "json", "into", "table", "p.SUMMARY", "p.DTSTART")
	if code != 0 {
		t.Fatalf("projected json failed: exit=%d stderr=%s", code, stderr)
	}
	if !strings.Contains(stdout, `"SUMMARY":"Sync"`) || !strings.Contains(stdout, `"DTSTART":"20240101T100000Z"`) {
		t.Errorf("unexpected ical json: %q", stdout)
	}

	badCode, _, badErr := run("-parser", "basic", "-input", "-", "-input-type", "ical", "-output-type", "jsonl")
	if badCode != 1 || !strings.Contains(badErr, "unsupported format: jsonl") {
		t.Errorf("expected exit 1 and unsupported format diagnostic, got code=%d stderr=%s", badCode, badErr)
	}
}
