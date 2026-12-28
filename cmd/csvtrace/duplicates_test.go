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

func TestCLI_DuplicateColumnsPolicies(t *testing.T) {
	dupCSV := "Item,Amount,Amount\nCoffee,5,15\nTea,3,9\n"

	run := func(args ...string) (int, string, string) {
		var stdout, stderr bytes.Buffer
		code := shared.Run(&shared.Config{
			Stdout:       &stdout,
			Stderr:       &stderr,
			Stdin:        strings.NewReader(dupCSV),
			Args:         args,
			Name:         "csvtrace",
			InputHandler: InputHandler,
			OutputHandler: func(data pimtrace.Data, outputType string, outputFile string, out io.Writer) error {
				return dataformats.OutputHandler(data, outputType, outputFile, customOutputs, out)
			},
		})
		return code, stdout.String(), stderr.String()
	}

	t.Run("default best-effort CSV passthrough preserves duplicate headers and all values", func(t *testing.T) {
		code, stdout, stderr := run("-parser", "basic", "-input", "-", "-input-type", "csv", "-output-type", "csv")
		if code != 0 {
			t.Fatalf("exit = %d, stderr = %s", code, stderr)
		}
		want := "Item,Amount,Amount\nCoffee,5,15\nTea,3,9\n"
		if stdout != want {
			t.Errorf("stdout = %q, want %q", stdout, want)
		}
	})

	t.Run("positional selection with f.as disambiguates and filters/sorts cleanly", func(t *testing.T) {
		code, stdout, stderr := run(
			"-parser", "basic", "-input", "-", "-input-type", "csv", "-output-type", "csv",
			"filter", "c.#3", "gt", ".10",
			"sort", "c.#2", "desc",
			"into", "table", "c.Item", "f.as[c.#2,.FirstAmt]", "f.as[c.#3,.SecondAmt]",
		)
		if code != 0 {
			t.Fatalf("exit = %d, stderr = %s", code, stderr)
		}
		want := "Item,FirstAmt,SecondAmt\nCoffee,5,15\n"
		if stdout != want {
			t.Errorf("stdout = %q, want %q", stdout, want)
		}
	})

	t.Run("ambiguous name lookup fails with actionable error instead of silent pick", func(t *testing.T) {
		code, _, stderr := run("-parser", "basic", "-input", "-", "-input-type", "csv", "-output-type", "csv", "into", "table", "c.Amount")
		if code != 1 {
			t.Fatalf("expected exit 1 for ambiguous column lookup, got %d (stderr: %s)", code, stderr)
		}
		if !strings.Contains(stderr, "ambiguous column") || !strings.Contains(stderr, "c.#2") {
			t.Errorf("expected ambiguous column diagnostic with positional hints, got: %s", stderr)
		}
	})

	t.Run("strict column-policy rejects duplicate input headers", func(t *testing.T) {
		code, _, stderr := run("-parser", "basic", "-input", "-", "-input-type", "csv", "-column-policy", "strict", "-output-type", "csv")
		if code != 1 {
			t.Fatalf("expected exit 1 under strict column-policy, got %d (stderr: %s)", code, stderr)
		}
		if !strings.Contains(stderr, "duplicate column") {
			t.Errorf("expected duplicate column diagnostic, got: %s", stderr)
		}
	})

	t.Run("describe lists duplicate columns with positional expressions", func(t *testing.T) {
		code, stdout, stderr := run("-input", "-", "-input-type", "csv", "-describe")
		if code != 0 {
			t.Fatalf("exit = %d, stderr = %s", code, stderr)
		}
		if !strings.Contains(stdout, "c.#2") || !strings.Contains(stdout, "c.#3") {
			t.Errorf("expected positional expressions c.#2 and c.#3 in describe output, got:\n%s", stdout)
		}
	})

	t.Run("invalid column-policy fails with usage error 2", func(t *testing.T) {
		code, _, stderr := run("-column-policy", "bogus", "-parser", "basic", "-input", "-", "-input-type", "csv", "-output-type", "csv")
		if code != 2 {
			t.Fatalf("expected exit 2, got %d (stderr: %s)", code, stderr)
		}
	})
}
