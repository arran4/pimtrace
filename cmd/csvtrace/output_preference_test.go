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

func runCSVWithOutputPref(t *testing.T, args []string, stdin string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := shared.Run(&shared.Config{
		Stdout:         &stdout,
		Stderr:         &stderr,
		Stdin:          strings.NewReader(stdin),
		Args:           args,
		Name:           "csvtrace",
		PrintQueryHelp: PrintQueryHelp,
		InputHandler:   InputHandler,
		OutputHandler: func(data pimtrace.Data, outputType string, outputFile string, w io.Writer) error {
			return dataformats.OutputHandler(data, outputType, outputFile, customOutputs, w)
		},
		InferInputType:         inferCSVInputType,
		SupportedInputTypes:    csvSupportedInputTypes,
		NativeOutputPreference: csvNativeOutputPreference,
		SupportsOutputType:     shared.SupportsStandardOutputType,
	})
	return code, stdout.String(), stderr.String()
}

func TestCSVTrace_OutputFormatNegotiation(t *testing.T) {
	csvPath := filepath.Join(t.TempDir(), "items.csv")
	if err := os.WriteFile(csvPath, []byte("Item,Cost\nPen,2\nBook,15\n"), 0644); err != nil {
		t.Fatal(err)
	}

	t.Run("filter retains native csv when output-type omitted (even with 0 rows)", func(t *testing.T) {
		code, stdout, stderr := runCSVWithOutputPref(t, []string{"-input", csvPath, "filter", "c.Item", "eq", ".Pen"}, "")
		if code != 0 || strings.TrimSpace(stdout) != "Item,Cost\nPen,2" {
			t.Fatalf("code=%d stdout=%q stderr=%q", code, stdout, stderr)
		}
		code0, stdout0, stderr0 := runCSVWithOutputPref(t, []string{"-input", csvPath, "filter", "c.Item", "eq", ".Nope"}, "")
		if code0 != 0 || stderr0 != "" || stdout0 != "" {
			t.Fatalf("0-row filter expected clean exit 0, got code=%d stdout=%q stderr=%q", code0, stdout0, stderr0)
		}
	})

	t.Run("into table and into summary negotiate table", func(t *testing.T) {
		code, stdout, stderr := runCSVWithOutputPref(t, []string{"-input", csvPath, "filter", "c.Cost", "gt", ".1", "sort", "c.Item", "into", "table", "c.Item", "c.Cost", "limit", "1"}, "")
		if code != 0 || !strings.Contains(stdout, "| ITEM") || !strings.Contains(stdout, "Book") {
			t.Fatalf("expected ascii table, code=%d stdout=%q stderr=%q", code, stdout, stderr)
		}
	})

	t.Run("explicit output-type always wins including list and unsupported failure", func(t *testing.T) {
		code, stdout, _ := runCSVWithOutputPref(t, []string{"-input", csvPath, "-output-type", "list", "into", "table", "c.Item"}, "")
		if code != 0 || !strings.Contains(stdout, "--output-types:") {
			t.Fatalf("explicit -output-type list should print help: code=%d stdout=%q", code, stdout)
		}
		codeBad, _, stderrBad := runCSVWithOutputPref(t, []string{"-input", csvPath, "-output-type", "unsupportedfmt", "into", "table", "c.Item"}, "")
		if codeBad != 1 || !strings.Contains(stderrBad, "Write Error") {
			t.Fatalf("explicit unsupported output-type must fail clearly without fallback: code=%d stderr=%q", codeBad, stderrBad)
		}
	})
}
