package shared

import (
	"bytes"
	"io"
	"pimtrace"
	"strings"
	"testing"
)

func TestInferInputTypeByExtension(t *testing.T) {
	rules := []ExtensionRule{
		{Suffix: ".mbox.tar.gz", InputType: "mboxtargz"},
		{Suffix: ".mbox.tgz", InputType: "mboxtargz"},
		{Suffix: ".mbox.tar", InputType: "mboxtar"},
		{Suffix: ".mbox.gz", InputType: "mboxgz"},
		{Suffix: ".mbox", InputType: "mbox"},
		{Suffix: ".eml", InputType: "mailfile"},
	}
	valid := []string{"mailfile", "mbox", "mboxgz", "mboxtar", "mboxtargz"}

	cases := []struct {
		file    string
		want    string
		wantErr bool
	}{
		{file: "archive.mbox", want: "mbox"},
		{file: "ARCHIVE.MBOX.TAR.GZ", want: "mboxtargz"},
		{file: "archive.mbox.tgz", want: "mboxtargz"},
		{file: "archive.mbox.tar", want: "mboxtar"},
		{file: "archive.mbox.gz", want: "mboxgz"},
		{file: "message.EML", want: "mailfile"},
		{file: "unknown.txt", wantErr: true},
		{file: "ambiguous.gz", wantErr: true},
		{file: "noext", wantErr: true},
	}

	for _, tc := range cases {
		got, err := InferInputTypeByExtension(tc.file, rules, valid)
		if tc.wantErr {
			if err == nil {
				t.Errorf("InferInputTypeByExtension(%q) expected error, got %q", tc.file, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("InferInputTypeByExtension(%q) unexpected error: %v", tc.file, err)
		}
		if got != tc.want {
			t.Errorf("InferInputTypeByExtension(%q) = %q, want %q", tc.file, got, tc.want)
		}
	}
}

func TestRun_DefaultsAndInferencePrecedence(t *testing.T) {
	rules := []ExtensionRule{
		{Suffix: ".csv", InputType: "csv"},
	}
	valid := []string{"csv"}
	infer := func(f string) (string, error) {
		return InferInputTypeByExtension(f, rules, valid)
	}

	t.Run("omitted parser defaults to basic and infers input-type from file extension", func(t *testing.T) {
		var gotInputType, gotOutputType string
		var stdout, stderr bytes.Buffer
		code := Run(&Config{
			Stdout:              &stdout,
			Stderr:              &stderr,
			Args:                []string{"-input", "expenses.CSV", "filter", ".1", "eq", ".1"},
			Name:                "csvtrace",
			InferInputType:      infer,
			SupportedInputTypes: valid,
			InputHandler: func(inputType string, inputFile string, ops ...any) (pimtrace.Data, error) {
				gotInputType = inputType
				return &mockData{}, nil
			},
			OutputHandler: func(data pimtrace.Data, outputType string, outputFile string, stdout io.Writer) error {
				gotOutputType = outputType
				return nil
			},
		})
		if code != 0 {
			t.Fatalf("expected exit 0, got %d, stderr=%q", code, stderr.String())
		}
		if gotInputType != "csv" {
			t.Fatalf("got inputType %q, want csv", gotInputType)
		}
		if gotOutputType != "list" {
			t.Fatalf("got outputType %q, want list (#48 keeps list default)", gotOutputType)
		}
	})

	t.Run("explicit -input-type overrides extension including -input-type list", func(t *testing.T) {
		for _, forced := range []string{"custom", "list"} {
			var gotInputType string
			var stdout, stderr bytes.Buffer
			code := Run(&Config{
				Stdout:              &stdout,
				Stderr:              &stderr,
				Args:                []string{"-input", "data.unknown", "-input-type", forced, "filter", ".1", "eq", ".1"},
				Name:                "csvtrace",
				InferInputType:      infer,
				SupportedInputTypes: valid,
				InputHandler: func(inputType string, inputFile string, ops ...any) (pimtrace.Data, error) {
					gotInputType = inputType
					return &mockData{}, nil
				},
			})
			if code != 0 {
				t.Fatalf("forced=%s expected exit 0, got %d, stderr=%q", forced, code, stderr.String())
			}
			if gotInputType != forced {
				t.Fatalf("got inputType %q, want %q", gotInputType, forced)
			}
		}
	})

	t.Run("stdin without -input-type returns actionable usage error", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := Run(&Config{
			Stdout:              &stdout,
			Stderr:              &stderr,
			Args:                []string{"filter", ".1", "eq", ".1"},
			Name:                "csvtrace",
			InferInputType:      infer,
			SupportedInputTypes: valid,
			InputHandler: func(inputType string, inputFile string, ops ...any) (pimtrace.Data, error) {
				t.Fatal("InputHandler should not be called when stdin has no -input-type")
				return nil, nil
			},
		})
		if code != 2 {
			t.Fatalf("expected exit 2, got %d", code)
		}
		if !strings.Contains(stderr.String(), "-input-type is required") || !strings.Contains(stderr.String(), "csv") {
			t.Fatalf("expected actionable stdin error mentioning -input-type and supported types, got %q", stderr.String())
		}
	})

	t.Run("unknown extension without -input-type returns actionable usage error", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := Run(&Config{
			Stdout:              &stdout,
			Stderr:              &stderr,
			Args:                []string{"-input", "notes.txt", "filter", ".1", "eq", ".1"},
			Name:                "csvtrace",
			InferInputType:      infer,
			SupportedInputTypes: valid,
			InputHandler: func(inputType string, inputFile string, ops ...any) (pimtrace.Data, error) {
				t.Fatal("InputHandler should not be called on unknown extension")
				return nil, nil
			},
		})
		if code != 2 {
			t.Fatalf("expected exit 2, got %d", code)
		}
		if !strings.Contains(stderr.String(), "notes.txt") || !strings.Contains(stderr.String(), "-input-type") {
			t.Fatalf("expected actionable unknown extension error, got %q", stderr.String())
		}
	})
}
