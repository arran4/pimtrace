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

func runICalCLI(t *testing.T, args []string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := shared.Run(&shared.Config{
		Stdout:         &stdout,
		Stderr:         &stderr,
		Stdin:          strings.NewReader(""),
		Args:           args,
		Name:           "icaltrace",
		PrintQueryHelp: PrintQueryHelp,
		PrintVersion: func(w io.Writer) {
		},
		InputHandler: InputHandler,
		OutputHandler: func(data pimtrace.Data, outputType string, outputFile string, stdout io.Writer) error {
			return OutputHandler(data, outputType, outputFile, stdout)
		},
		IncludeGeneric: true,
	})
	return code, stdout.String(), stderr.String()
}

func TestICaltrace_GenericExtensionComponentsCLI(t *testing.T) {
	tmpDir := t.TempDir()
	mixedPath := filepath.Join(tmpDir, "mixed.ics")
	mixedICS := strings.Join([]string{
		"BEGIN:VCALENDAR",
		"VERSION:2.0",
		"PRODID:-//example//mixed//EN",
		"BEGIN:VEVENT",
		"UID:evt-1",
		"SUMMARY:Normal Event",
		"DTSTART:20260301T090000Z",
		"DTEND:20260301T100000Z",
		"END:VEVENT",
		"BEGIN:X-CUSTOM",
		"UID:ext-1",
		"SUMMARY:Extension Entry",
		"X-LEVEL:high",
		"END:X-CUSTOM",
		"END:VCALENDAR",
	}, "\r\n")
	if err := os.WriteFile(mixedPath, []byte(mixedICS), 0644); err != nil {
		t.Fatal(err)
	}

	extOnlyPath := filepath.Join(tmpDir, "ext-only.ics")
	extOnlyICS := strings.Join([]string{
		"BEGIN:VCALENDAR",
		"VERSION:2.0",
		"PRODID:-//example//ext-only//EN",
		"BEGIN:X-ONLY",
		"UID:only-1",
		"SUMMARY:Only Extension",
		"END:X-ONLY",
		"END:VCALENDAR",
	}, "\r\n")
	if err := os.WriteFile(extOnlyPath, []byte(extOnlyICS), 0644); err != nil {
		t.Fatal(err)
	}

	t.Run("default mode keeps standard rows, clean stdout, actionable stderr notice", func(t *testing.T) {
		code, stdout, stderr := runICalCLI(t, []string{
			"-input-type", "ical", "-input", mixedPath,
			"-parser", "basic", "-output-type", "table",
			"into", "table", "component", "p.SUMMARY",
		})
		if code != 0 {
			t.Fatalf("expected exit 0, got %d, stderr=%q", code, stderr)
		}
		if !strings.Contains(stdout, "Normal Event") || !strings.Contains(stdout, "VEVENT") {
			t.Fatalf("expected VEVENT row in stdout, got %q", stdout)
		}
		if strings.Contains(stdout, "Extension Entry") || strings.Contains(stdout, "X-CUSTOM") {
			t.Fatalf("did not expect extension component row or notice in stdout: %q", stdout)
		}
		if !strings.Contains(stderr, "X-CUSTOM") || !strings.Contains(stderr, "-include-generic") {
			t.Fatalf("expected actionable notice on stderr naming X-CUSTOM and -include-generic, got %q", stderr)
		}
	})

	t.Run("describe on extension-only calendar surfaces component token and properties", func(t *testing.T) {
		code, stdout, stderr := runICalCLI(t, []string{
			"-input-type", "ical", "-input", extOnlyPath, "-describe",
		})
		if code != 0 {
			t.Fatalf("expected exit 0, got %d, stderr=%q", code, stderr)
		}
		if !strings.Contains(stdout, "X-ONLY") || !strings.Contains(stdout, "SUMMARY") {
			t.Fatalf("expected -describe stdout to discover X-ONLY and properties, got %q", stdout)
		}
		if !strings.Contains(stderr, "X-ONLY") {
			t.Fatalf("expected stderr notice naming X-ONLY, got %q", stderr)
		}
	})

	t.Run("include-generic enables filtering and projecting extension components", func(t *testing.T) {
		code, stdout, stderr := runICalCLI(t, []string{
			"-input-type", "ical", "-input", mixedPath,
			"-include-generic", "-parser", "basic", "-output-type", "table",
			"filter", "component", "eq", ".X-CUSTOM",
			"into", "table", "component", "p.SUMMARY", "p.X-LEVEL",
		})
		if code != 0 {
			t.Fatalf("expected exit 0, got %d, stderr=%q", code, stderr)
		}
		if !strings.Contains(stdout, "Extension Entry") || !strings.Contains(stdout, "high") {
			t.Fatalf("expected extension row fields in stdout, got %q", stdout)
		}
		if strings.Contains(stdout, "Normal Event") {
			t.Fatalf("expected VEVENT filtered out, got %q", stdout)
		}
		if strings.TrimSpace(stderr) != "" {
			t.Fatalf("expected empty stderr with -include-generic, got %q", stderr)
		}
	})
}
