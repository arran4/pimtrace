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

func TestMailTrace_DefaultsAndArchiveInference(t *testing.T) {
	for _, tc := range []struct {
		file string
		want string
	}{
		{"mail.eml", "mailfile"},
		{"inbox.mbox", "mbox"},
		{"inbox.mbox.gz", "mboxgz"},
		{"inbox.mbox.tar", "mboxtar"},
		{"inbox.mbox.tar.gz", "mboxtargz"},
		{"inbox.mbox.tgz", "mboxtargz"},
	} {
		got, err := inferMailInputType(tc.file)
		if err != nil || got != tc.want {
			t.Errorf("inferMailInputType(%q) = (%q, %v), want %q", tc.file, got, err, tc.want)
		}
	}

	tmpDir := t.TempDir()
	mboxPath := filepath.Join(tmpDir, "mail.mbox")
	mboxContent := "From a@example.com Mon Jan  1 00:00:00 2024\nFrom: Alice <a@example.com>\nSubject: Hello Defaults\n\nBody\n"
	if err := os.WriteFile(mboxPath, []byte(mboxContent), 0644); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	code := shared.Run(&shared.Config{
		Stdout:              &stdout,
		Stderr:              &stderr,
		Stdin:               strings.NewReader(""),
		Args:                []string{"-input", mboxPath, "-output-type", "csv", "into", "table", "h.Subject"},
		Name:                "mailtrace",
		PrintQueryHelp:      PrintQueryHelp,
		InputHandler:        InputHandler,
		InferInputType:      inferMailInputType,
		SupportedInputTypes: mailSupportedInputTypes,
		OutputHandler: func(data pimtrace.Data, outputType string, outputFile string, w io.Writer) error {
			return OutputHandler(data, outputType, outputFile, w)
		},
	})
	if code != 0 || !strings.Contains(stdout.String(), "Hello Defaults") {
		t.Fatalf("mail defaults failed: code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
}
