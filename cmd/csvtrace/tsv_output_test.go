package main

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"pimtrace"
	"pimtrace/cmd/shared"
	"pimtrace/dataformats"
	"strings"
	"testing"
)

func TestCLI_TSVOutputAndShellPipeline(t *testing.T) {
	csvInput := "Category,Amount,Amount\nFood,100,10\nTravel,45,5\n"

	run := func(args ...string) (int, string, string) {
		var stdout, stderr bytes.Buffer
		code := shared.Run(&shared.Config{
			Stdout:       &stdout,
			Stderr:       &stderr,
			Stdin:        strings.NewReader(csvInput),
			Args:         args,
			Name:         "csvtrace",
			InputHandler: InputHandler,
			OutputHandler: func(data pimtrace.Data, outputType string, outputFile string, out io.Writer) error {
				return dataformats.OutputHandler(data, outputType, outputFile, customOutputs, out)
			},
		})
		return code, stdout.String(), stderr.String()
	}

	t.Run("stdin to stdout preserves duplicate headers and values", func(t *testing.T) {
		code, stdout, stderr := run("-parser", "basic", "-input", "-", "-input-type", "csv", "-output-type", "tsv")
		if code != 0 {
			t.Fatalf("exit = %d, stderr = %s", code, stderr)
		}
		want := "Category\tAmount\tAmount\nFood\t100\t10\nTravel\t45\t5\n"
		if stdout != want {
			t.Errorf("stdout = %q, want %q", stdout, want)
		}
	})

	t.Run("named output file writes TSV with empty stdout", func(t *testing.T) {
		outPath := filepath.Join(t.TempDir(), "summary.tsv")
		code, stdout, stderr := run(
			"-parser", "basic", "-input", "-", "-input-type", "csv", "-output", outPath, "-output-type", "tsv",
			"into", "summary", "c.Category", "calculate", "f.sum[c.#2]", "sort", "c.Category", "asc",
		)
		if code != 0 {
			t.Fatalf("exit = %d, stderr = %s", code, stderr)
		}
		if stdout != "" {
			t.Errorf("expected empty stdout, got %q", stdout)
		}
		b, err := os.ReadFile(outPath)
		if err != nil {
			t.Fatal(err)
		}
		want := "Category\tsum---\nFood\t100\nTravel\t45\n"
		if string(b) != want {
			t.Errorf("file TSV = %q, want %q", string(b), want)
		}
	})

	t.Run("pipes cleanly into cut", func(t *testing.T) {
		cutPath, err := exec.LookPath("cut")
		if err != nil {
			t.Skip("cut not installed")
		}
		code, stdout, stderr := run("-parser", "basic", "-input", "-", "-input-type", "csv", "-output-type", "tsv", "into", "table", "c.Category", "f.as[c.#2,.Amount]")
		if code != 0 {
			t.Fatalf("exit = %d, stderr = %s", code, stderr)
		}
		cmd := exec.Command(cutPath, "-f2")
		cmd.Stdin = strings.NewReader(stdout)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("cut failed: %v\n%s", err, out)
		}
		if strings.TrimSpace(string(out)) != "Amount\n100\n45" {
			t.Errorf("cut output = %q", string(out))
		}
	})
}
