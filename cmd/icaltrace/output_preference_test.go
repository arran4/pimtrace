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

func TestICalTrace_OutputFormatNegotiation(t *testing.T) {
	icsPath := filepath.Join(t.TempDir(), "cal.ics")
	icsData := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nBEGIN:VEVENT\r\nUID:e1\r\nSUMMARY:Meet\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
	if err := os.WriteFile(icsPath, []byte(icsData), 0644); err != nil {
		t.Fatal(err)
	}

	run := func(args []string) (int, string, string) {
		var stdout, stderr bytes.Buffer
		code := shared.Run(&shared.Config{
			Stdout:         &stdout,
			Stderr:         &stderr,
			Stdin:          strings.NewReader(""),
			Args:           args,
			Name:           "icaltrace",
			PrintQueryHelp: PrintQueryHelp,
			InputHandler:   InputHandler,
			OutputHandler: func(data pimtrace.Data, outputType string, outputFile string, w io.Writer) error {
				return OutputHandler(data, outputType, outputFile, w)
			},
			InferInputType:         inferICalInputType,
			SupportedInputTypes:    icalSupportedInputTypes,
			NativeOutputPreference: icalNativeOutputPreference,
			SupportsOutputType:     shared.SupportsStandardOutputType,
		})
		return code, stdout.String(), stderr.String()
	}

	// Row-preserving filter keeps native ical output
	code, stdout, stderr := run([]string{"-input", icsPath, "filter", "p.SUMMARY", "eq", ".Meet"})
	if code != 0 || !strings.Contains(stdout, "BEGIN:VCALENDAR") || !strings.Contains(stdout, "SUMMARY:Meet") {
		t.Fatalf("expected native ical, code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}

	// into table negotiates table output
	codeT, stdoutT, stderrT := run([]string{"-input", icsPath, "into", "table", "p.SUMMARY"})
	if codeT != 0 || !strings.Contains(stdoutT, "SUMMARY") || !strings.Contains(stdoutT, "Meet") || strings.Contains(stdoutT, "BEGIN:VCALENDAR") {
		t.Fatalf("expected table output, code=%d stdout=%q stderr=%q", codeT, stdoutT, stderrT)
	}
}
