package shared

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"pimtrace"
	"pimtrace/ast"
	"pimtrace/dataformats/maildata"
	"strings"
	"testing"
)

type csvOnlyMockData struct {
	count int
}

func (m *csvOnlyMockData) Truncate(n int) pimtrace.Data                       { return m }
func (m *csvOnlyMockData) SetEntry(n int, entry pimtrace.Entry) pimtrace.Data { return m }
func (m *csvOnlyMockData) Len() int                                           { return m.count }
func (m *csvOnlyMockData) Entry(n int) pimtrace.Entry                         { return nil }
func (m *csvOnlyMockData) NewSelf() pimtrace.Data                             { return m }
func (m *csvOnlyMockData) WriteCSVFile(string) error                          { return nil }
func (m *csvOnlyMockData) WriteCSVStream(io.Writer, string) error             { return nil }

var _ pimtrace.CSVOutputCapable = (*csvOnlyMockData)(nil)

type allCapableMockData struct{ mockData }

func (m *allCapableMockData) WriteCSVFile(string) error               { return nil }
func (m *allCapableMockData) WriteCSVStream(io.Writer, string) error  { return nil }
func (m *allCapableMockData) WriteTableFile(string) error             { return nil }
func (m *allCapableMockData) WriteTableStream(io.Writer, string) error { return nil }
func (m *allCapableMockData) WriteICalFile(string) error              { return nil }
func (m *allCapableMockData) WriteICalStream(io.Writer, string) error { return nil }
func (m *allCapableMockData) WriteMailFile(string) error              { return nil }
func (m *allCapableMockData) WriteMailStream(io.Writer, string) error { return nil }
func (m *allCapableMockData) WriteMBoxFile(string) error              { return nil }
func (m *allCapableMockData) WriteMBoxStream(io.Writer, string) error { return nil }

func TestAST_PreferredOutputFormat(t *testing.T) {
	if got := ast.PreferredOutputFormat(&ast.FilterStatement{}); got != "" {
		t.Errorf("FilterStatement pref = %q, want empty", got)
	}
	if got := ast.PreferredOutputFormat(&ast.SortTransformer{}); got != "" {
		t.Errorf("SortTransformer pref = %q, want empty", got)
	}
	if got := ast.PreferredOutputFormat(&ast.LimitTransformer{Limit: 1}); got != "" {
		t.Errorf("LimitTransformer pref = %q, want empty", got)
	}
	if got := ast.PreferredOutputFormat(&ast.TableTransformer{}); got != "table" {
		t.Errorf("TableTransformer pref = %q, want table", got)
	}
	if got := ast.PreferredOutputFormat(&ast.GroupTransformer{}); got != "table" {
		t.Errorf("GroupTransformer pref = %q, want table", got)
	}
	if got := ast.PreferredOutputFormat(&maildata.MBoxOutput{}); got != "mbox" {
		t.Errorf("MBoxOutput pref = %q, want mbox", got)
	}

	// Multi-stage pipeline: filter -> into table -> sort -> limit preserves table;
	// filter -> into table -> into mbox resolves last preference (mbox).
	c1 := &ast.CompoundStatement{
		Statements: []ast.Operation{
			&ast.FilterStatement{},
			&ast.TableTransformer{},
			&ast.SortTransformer{},
			&ast.LimitTransformer{Limit: 1},
		},
	}
	if got := ast.PreferredOutputFormat(c1); got != "table" {
		t.Errorf("compound table+sort+limit pref = %q, want table", got)
	}

	c2 := &ast.CompoundStatement{
		Statements: []ast.Operation{
			&ast.TableTransformer{},
			&maildata.MBoxOutput{},
			&ast.FilterStatement{},
		},
	}
	if got := ast.PreferredOutputFormat(c2); got != "mbox" {
		t.Errorf("compound table->mbox->filter pref = %q, want mbox", got)
	}
}

func TestResolveOutputType_DecisionMatrix(t *testing.T) {
	nativeFn := func(inputType string) string {
		switch inputType {
		case "csv":
			return "csv"
		case "ical":
			return "ical"
		case "mailfile":
			return "mailfile"
		case "mbox", "mboxgz", "mboxtar", "mboxtargz":
			return "mbox"
		default:
			return "list"
		}
	}

	t.Run("explicit output-type always wins including list and unsupported", func(t *testing.T) {
		var stderr bytes.Buffer
		if got := ResolveOutputType(true, "list", "csv", &ast.TableTransformer{}, &allCapableMockData{}, nativeFn, SupportsStandardOutputType, &stderr); got != "list" {
			t.Errorf("explicit list got %q, want list", got)
		}
		if got := ResolveOutputType(true, "bogus", "csv", &ast.TableTransformer{}, &allCapableMockData{}, nativeFn, SupportsStandardOutputType, &stderr); got != "bogus" {
			t.Errorf("explicit bogus got %q, want bogus (must not fall back)", got)
		}
		if stderr.Len() != 0 {
			t.Errorf("unexpected stderr on explicit override: %q", stderr.String())
		}
	})

	t.Run("row-preserving ops keep native preference regardless of 0 or 1 rows", func(t *testing.T) {
		for _, in := range []string{"csv", "ical", "mailfile", "mbox", "mboxgz", "mboxtar", "mboxtargz"} {
			var stderr bytes.Buffer
			ops := &ast.CompoundStatement{Statements: []ast.Operation{&ast.FilterStatement{}, &ast.SortTransformer{}, &ast.LimitTransformer{Limit: 0}}}
			got := ResolveOutputType(false, "list", in, ops, &allCapableMockData{}, nativeFn, SupportsStandardOutputType, &stderr)
			want := nativeFn(in)
			if got != want {
				t.Errorf("input %s got %q, want %q", in, got, want)
			}
			if stderr.Len() != 0 {
				t.Errorf("unexpected stderr: %q", stderr.String())
			}
		}
	})

	t.Run("unsupported native preference on final data falls back to list with stderr diagnostic", func(t *testing.T) {
		var stderr bytes.Buffer
		got := ResolveOutputType(false, "list", "csv", &ast.TableTransformer{}, &csvOnlyMockData{count: 1}, nativeFn, SupportsStandardOutputType, &stderr)
		if got != "list" {
			t.Errorf("expected fallback to list when table unsupported, got %q", got)
		}
		if !strings.Contains(stderr.String(), "falling back to list") || !strings.Contains(stderr.String(), "table") {
			t.Errorf("expected stderr notice explaining fallback, got %q", stderr.String())
		}
	})
}

func TestRun_OutputNegotiationAndErrorNoTruncation(t *testing.T) {
	tmpDir := t.TempDir()
	outPath := filepath.Join(tmpDir, "existing.csv")
	if err := os.WriteFile(outPath, []byte("keep-original-contents\n"), 0644); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	code := Run(&Config{
		Stdout:                 &stdout,
		Stderr:                 &stderr,
		Args:                   []string{"-input-type", "csv", "-input", "-", "-output", outPath, "filter", "invalid_syntax"},
		Name:                   "csvtrace",
		NativeOutputPreference: func(in string) string { return "csv" },
		SupportsOutputType:     SupportsStandardOutputType,
		InputHandler: func(inputType string, inputFile string, ops ...any) (pimtrace.Data, error) {
			return &allCapableMockData{}, nil
		},
		OutputHandler: func(data pimtrace.Data, outputType string, outputFile string, stdout io.Writer) error {
			t.Fatal("OutputHandler must not be called on parse/execute failure")
			return nil
		},
	})
	if code != 2 {
		t.Fatalf("expected parse error exit 2, got %d", code)
	}
	b, err := os.ReadFile(outPath)
	if err != nil || string(b) != "keep-original-contents\n" {
		t.Fatalf("output file modified/truncated on error: %q (%v)", string(b), err)
	}
}
