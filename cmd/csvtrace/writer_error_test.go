package main

import (
	"bytes"
	"errors"
	"io"
	"pimtrace"
	"pimtrace/cmd/shared"
	"pimtrace/dataformats"
	"strings"
	"testing"
)

type cliFailWriter struct{ err error }

func (w *cliFailWriter) Write(p []byte) (int, error) { return 0, w.err }

func TestCLI_TableWriteErrorExitsNonZero(t *testing.T) {
	wantErr := errors.New("stdout pipe broken")
	var stderr bytes.Buffer
	cfg := &shared.Config{
		Stdout:       &cliFailWriter{err: wantErr},
		Stderr:       &stderr,
		Stdin:        strings.NewReader("Name,Amount\nCoffee,5\n"),
		Args:         []string{"-parser", "basic", "-input", "-", "-input-type", "csv", "-output-type", "table", "into", "table", "c.Name", "c.Amount"},
		Name:         "csvtrace",
		InputHandler: InputHandler,
		OutputHandler: func(data pimtrace.Data, outputType string, outputFile string, stdout io.Writer) error {
			return dataformats.OutputHandler(data, outputType, outputFile, customOutputs, stdout)
		},
	}

	code := shared.Run(cfg)
	if code != 1 {
		t.Fatalf("expected exit code 1 on table write error, got %d (stderr: %s)", code, stderr.String())
	}
	if !strings.Contains(stderr.String(), "Write Error:") || !strings.Contains(stderr.String(), "stdout pipe broken") {
		t.Errorf("expected Write Error diagnostic on stderr, got: %s", stderr.String())
	}
}
