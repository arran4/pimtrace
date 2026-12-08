package main

import (
	"bytes"
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
	"pimtrace"
	"pimtrace/cmd/shared"
	"strings"
	"testing"
)

func TestMailTrace_OutputFormatNegotiation(t *testing.T) {
	tmpDir := t.TempDir()
	mboxPath := filepath.Join(tmpDir, "box.mbox")
	mboxContent := "From a@example.com Mon Jan  1 00:00:00 2024\nFrom: a@example.com\nSubject: Alpha\n\nBody\n"
	if err := os.WriteFile(mboxPath, []byte(mboxContent), 0644); err != nil {
		t.Fatal(err)
	}

	mboxGzPath := filepath.Join(tmpDir, "box.mbox.gz")
	f, err := os.Create(mboxGzPath)
	if err != nil {
		t.Fatal(err)
	}
	gw := gzip.NewWriter(f)
	if _, err := gw.Write([]byte(mboxContent)); err != nil {
		t.Fatal(err)
	}
	_ = gw.Close()
	_ = f.Close()

	run := func(args []string) (int, string, string) {
		var stdout, stderr bytes.Buffer
		code := shared.Run(&shared.Config{
			Stdout:         &stdout,
			Stderr:         &stderr,
			Stdin:          strings.NewReader(""),
			Args:           args,
			Name:           "mailtrace",
			PrintQueryHelp: PrintQueryHelp,
			InputHandler:   InputHandler,
			OutputHandler: func(data pimtrace.Data, outputType string, outputFile string, w io.Writer) error {
				return OutputHandler(data, outputType, outputFile, w)
			},
			InferInputType:         inferMailInputType,
			SupportedInputTypes:    mailSupportedInputTypes,
			NativeOutputPreference: mailNativeOutputPreference,
			SupportsOutputType:     shared.SupportsStandardOutputType,
		})
		return code, stdout.String(), stderr.String()
	}

	// Archive .mbox.gz retains logical mbox native preference
	code, stdout, stderr := run([]string{"-input", mboxGzPath, "filter", "h.Subject", "eq", ".Alpha"})
	if code != 0 || !strings.HasPrefix(stdout, "From ") || !strings.Contains(stdout, "Subject: Alpha") {
		t.Fatalf("mboxgz native output failed: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}

	// into table negotiates table
	codeT, stdoutT, stderrT := run([]string{"-input", mboxPath, "into", "table", "h.Subject"})
	if codeT != 0 || !strings.Contains(stdoutT, "SUBJECT") || !strings.Contains(stdoutT, "Alpha") {
		t.Fatalf("table negotiation failed: code=%d stdout=%q stderr=%q", codeT, stdoutT, stderrT)
	}

	// into mbox negotiates mbox even after table-less chain
	codeM, stdoutM, stderrM := run([]string{"-input", mboxPath, "filter", "h.Subject", "eq", ".Alpha", "into", "mbox"})
	if codeM != 0 || !strings.HasPrefix(stdoutM, "From ") || !strings.Contains(stdoutM, "Subject: Alpha") {
		t.Fatalf("into mbox failed: code=%d stdout=%q stderr=%q", codeM, stdoutM, stderrM)
	}
}
