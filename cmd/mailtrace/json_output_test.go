package main

import (
	"bytes"
	"io"
	"pimtrace"
	"pimtrace/cmd/shared"
	"strings"
	"testing"
)

func TestCLI_MailProjectedJSONAndUnprojectedError(t *testing.T) {
	eml := "From: alice@example.com\nSubject: Q1 Report\n\nBody\n"

	run := func(args ...string) (int, string, string) {
		var stdout, stderr bytes.Buffer
		code := shared.Run(&shared.Config{
			Stdout:       &stdout,
			Stderr:       &stderr,
			Stdin:        strings.NewReader(eml),
			Args:         args,
			Name:         "mailtrace",
			InputHandler: InputHandler,
			OutputHandler: func(data pimtrace.Data, outputType string, outputFile string, out io.Writer) error {
				return OutputHandler(data, outputType, outputFile, out)
			},
		})
		return code, stdout.String(), stderr.String()
	}

	code, stdout, stderr := run("-parser", "basic", "-input", "-", "-input-type", "mailfile", "-output-type", "jsonl", "into", "table", "h.From", "h.Subject")
	if code != 0 {
		t.Fatalf("projected jsonl failed: exit=%d stderr=%s", code, stderr)
	}
	if strings.TrimSpace(stdout) != `{"From":"alice@example.com","Subject":"Q1 Report"}` {
		t.Errorf("unexpected mail jsonl: %q", stdout)
	}

	// Unprojected maildata fails clearly
	badCode, _, badErr := run("-parser", "basic", "-input", "-", "-input-type", "mailfile", "-output-type", "json")
	if badCode != 1 || !strings.Contains(badErr, "unsupported format: json") {
		t.Errorf("expected exit 1 and unsupported format diagnostic, got code=%d stderr=%s", badCode, badErr)
	}
}
