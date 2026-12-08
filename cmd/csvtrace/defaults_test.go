package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"pimtrace"
	"pimtrace/cmd/shared"
	"pimtrace/dataformats"
	"strings"
	"testing"
)

func TestCSVTrace_DefaultsAndInference(t *testing.T) {
	tmpDir := t.TempDir()
	csvPath := filepath.Join(tmpDir, "expenses.csv")
	if err := os.WriteFile(csvPath, []byte("Category,Amount\nFood,12\nTravel,50\n"), 0644); err != nil {
		t.Fatal(err)
	}
	txtPath := filepath.Join(tmpDir, "notes.txt")
	if err := os.WriteFile(txtPath, []byte("Category,Amount\nFood,12\n"), 0644); err != nil {
		t.Fatal(err)
	}

	run := func(args []string) (int, string, string) {
		var stdout, stderr bytes.Buffer
		code := shared.Run(&shared.Config{
			Stdout:              &stdout,
			Stderr:              &stderr,
			Stdin:               strings.NewReader("Category,Amount\nFood,12\n"),
			Args:                args,
			Name:                "csvtrace",
			PrintQueryHelp:      PrintQueryHelp,
			InputHandler:        InputHandler,
			InferInputType:      inferCSVInputType,
			SupportedInputTypes: csvSupportedInputTypes,
			OutputHandler: func(data pimtrace.Data, outputType string, outputFile string, w io.Writer) error {
				return dataformats.OutputHandler(data, outputType, outputFile, customOutputs, w)
			},
		})
		return code, stdout.String(), stderr.String()
	}

	// Concise invocation without -parser or -input-type
	code, stdout, stderr := run([]string{"-input", csvPath, "-output-type", "csv", "filter", "c.Category", "eq", ".Food"})
	if code != 0 || !strings.Contains(stdout, "Food,12") {
		t.Fatalf("concise invocation failed: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}

	// Unknown extension fails deterministically with exit 2
	code, _, stderr = run([]string{"-input", txtPath, "-output-type", "csv", "filter", "c.Category", "eq", ".Food"})
	if code != 2 || !strings.Contains(stderr, "notes.txt") {
		t.Fatalf("unknown extension expected exit 2, got %d stderr=%q", code, stderr)
	}

	// Explicit -input-type overrides unknown extension
	code, stdout, stderr = run([]string{"-input", txtPath, "-input-type", "csv", "-output-type", "csv", "filter", "c.Category", "eq", ".Food"})
	if code != 0 || !strings.Contains(stdout, "Food,12") {
		t.Fatalf("explicit override failed: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}

	// Stdin without -input-type fails deterministically with exit 2
	code, _, stderr = run([]string{"-output-type", "csv", "filter", "c.Category", "eq", ".Food"})
	if code != 2 || !strings.Contains(stderr, "-input-type is required") {
		t.Fatalf("stdin without -input-type expected exit 2, got %d stderr=%q", code, stderr)
	}

	// Stdin WITH explicit -input-type succeeds
	code, stdout, stderr = run([]string{"-input", "-", "-input-type", "csv", "-output-type", "csv", "filter", "c.Category", "eq", ".Food"})
	if code != 0 || !strings.Contains(stdout, "Food,12") {
		t.Fatalf("stdin with explicit -input-type failed: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
}
