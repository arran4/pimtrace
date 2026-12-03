package main

import (
	"bytes"
	"io"
	"pimtrace"
	"pimtrace/cmd/shared"
	"pimtrace/dataformats"
	"strings"
	"testing"
)

func TestCLI_DecimalSumAndComparisons(t *testing.T) {
	run := func(stdin string, args ...string) (int, string, string) {
		var stdout, stderr bytes.Buffer
		code := shared.Run(&shared.Config{
			Stdout:       &stdout,
			Stderr:       &stderr,
			Stdin:        strings.NewReader(stdin),
			Args:         args,
			Name:         "csvtrace",
			InputHandler: InputHandler,
			OutputHandler: func(data pimtrace.Data, outputType string, outputFile string, out io.Writer) error {
				return dataformats.OutputHandler(data, outputType, outputFile, customOutputs, out)
			},
		})
		return code, stdout.String(), stderr.String()
	}

	t.Run("real CSV decimal expenses with blanks, exact 0.1+0.2, filter and sort", func(t *testing.T) {
		csvData := "Category,Amount\n" +
			"Exact,0.1\n" +
			"Exact,0.2\n" +
			"Exact,\n" +
			"Food,100.25\n" +
			"Food,50.25\n" +
			"Travel,100\n" +
			"Travel,50\n"

		code, stdout, stderr := run(
			csvData,
			"-parser", "basic", "-input", "-", "-input-type", "csv", "-output-type", "csv",
			"into", "summary", "c.Category", "calculate", "f.sum[c.Amount]",
			"sort", "c.sum-Amount", "desc",
		)
		if code != 0 {
			t.Fatalf("exit = %d, stderr = %s", code, stderr)
		}
		want := "Category,sum-Amount\nFood,150.5\nTravel,150\nExact,0.3\n"
		if stdout != want {
			t.Errorf("stdout = %q, want %q", stdout, want)
		}

		// Verify post-summary filter on exact decimal total
		fCode, fOut, fErr := run(
			csvData,
			"-parser", "basic", "-input", "-", "-input-type", "csv", "-output-type", "csv",
			"into", "summary", "c.Category", "calculate", "f.sum[c.Amount]",
			"filter", "c.sum-Amount", "eq", ".0.3",
		)
		if fCode != 0 {
			t.Fatalf("filter exit = %d, stderr = %s", fCode, fErr)
		}
		if fOut != "Category,sum-Amount\nExact,0.3\n" {
			t.Errorf("filtered decimal output = %q", fOut)
		}
	})

	t.Run("nonnumeric CSV cell in f.sum fails cleanly with exit 1", func(t *testing.T) {
		csvData := "Category,Amount\nFood,10.50\nFood,N/A\n"
		code, stdout, stderr := run(
			csvData,
			"-parser", "basic", "-input", "-", "-input-type", "csv", "-output-type", "csv",
			"into", "summary", "c.Category", "calculate", "f.sum[c.Amount]",
		)
		if code != 1 {
			t.Fatalf("expected exit 1 on nonnumeric sum input, got %d (stderr: %s)", code, stderr)
		}
		if stdout != "" {
			t.Errorf("expected empty stdout on execution failure, got %q", stdout)
		}
		if !strings.Contains(stderr, "Execute Error:") || !strings.Contains(stderr, "non-numeric") {
			t.Errorf("expected actionable Execute Error on stderr, got: %s", stderr)
		}
	})
}
