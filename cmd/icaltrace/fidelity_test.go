package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	ics "github.com/arran4/golang-ical"
)

func TestICaltrace_NativeExportFidelityCLI(t *testing.T) {
	tmpDir := t.TempDir()
	srcPath := filepath.Join(tmpDir, "source.ics")
	src := strings.Join([]string{
		"BEGIN:VCALENDAR",
		"VERSION:2.0",
		"PRODID:-//CLI//Fidelity//EN",
		"X-WR-CALNAME:Team Schedule",
		"BEGIN:VTIMEZONE",
		"TZID:America/New_York",
		"BEGIN:STANDARD",
		"DTSTART:19701101T020000",
		"TZOFFSETFROM:-0400",
		"TZOFFSETTO:-0500",
		"END:STANDARD",
		"END:VTIMEZONE",
		"BEGIN:VEVENT",
		"UID:keep-1",
		"SUMMARY:Important Sync",
		"DTSTART;TZID=America/New_York:20260120T090000",
		"BEGIN:VALARM",
		"ACTION:DISPLAY",
		"TRIGGER:-PT10M",
		"END:VALARM",
		"END:VEVENT",
		"BEGIN:VEVENT",
		"UID:drop-1",
		"SUMMARY:Optional Social",
		"DTSTART;TZID=America/New_York:20260120T180000",
		"END:VEVENT",
		"BEGIN:X-CUSTOM-META",
		"UID:meta-1",
		"X-KEY:val",
		"END:X-CUSTOM-META",
		"END:VCALENDAR",
	}, "\r\n")
	if err := os.WriteFile(srcPath, []byte(src), 0644); err != nil {
		t.Fatal(err)
	}

	// 1. Native -output-type ical preserves metadata, VTIMEZONE, alarm, and passthrough X-* without resurrecting dropped VEVENT
	code, stdout, stderr := runICalCLI(t, []string{
		"-input-type", "ical", "-input", srcPath,
		"-parser", "basic", "-output-type", "ical",
		"filter", "p.SUMMARY", "eq", ".Important Sync",
	})
	if code != 0 {
		t.Fatalf("native ical export exit %d, stderr=%q", code, stderr)
	}
	if strings.Contains(stdout, "METHOD:") {
		t.Fatalf("unexpected fabricated METHOD:\n%s", stdout)
	}
	if strings.Contains(stdout, "Optional Social") {
		t.Fatalf("filtered-out event resurrected in native output:\n%s", stdout)
	}
	if !strings.Contains(stdout, "VTIMEZONE") || !strings.Contains(stdout, "VALARM") || !strings.Contains(stdout, "X-CUSTOM-META") {
		t.Fatalf("native output missing VTIMEZONE, VALARM, or X-CUSTOM-META:\n%s", stdout)
	}
	if _, err := ics.ParseCalendar(strings.NewReader(stdout)); err != nil {
		t.Fatalf("exported native ical invalid: %v", err)
	}

	// 2. Tabular projection stays separate from native iCalendar export
	codeT, stdoutT, stderrT := runICalCLI(t, []string{
		"-input-type", "ical", "-input", srcPath,
		"-parser", "basic", "-output-type", "csv",
		"filter", "p.SUMMARY", "eq", ".Important Sync",
		"into", "table", "p.SUMMARY", "p.UID",
	})
	if codeT != 0 {
		t.Fatalf("csv projection exit %d, stderr=%q", codeT, stderrT)
	}
	if !strings.Contains(stdoutT, "Important Sync,keep-1") {
		t.Fatalf("unexpected csv projection output: %q", stdoutT)
	}
}
