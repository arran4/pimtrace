package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestICaltrace_NestedSubcomponentsCLI(t *testing.T) {
	tmpDir := t.TempDir()
	icsPath := filepath.Join(tmpDir, "alarms.ics")
	icsBody := strings.Join([]string{
		"BEGIN:VCALENDAR",
		"VERSION:2.0",
		"PRODID:-//example//cli-alarms//EN",
		"BEGIN:VEVENT",
		"UID:e0",
		"SUMMARY:No Alarm",
		"DTSTART:20260301T080000Z",
		"DTEND:20260301T090000Z",
		"END:VEVENT",
		"BEGIN:VEVENT",
		"UID:e1",
		"SUMMARY:Ten Minute Standby",
		"DTSTART:20260301T100000Z",
		"DTEND:20260301T110000Z",
		"BEGIN:VALARM",
		"ACTION:DISPLAY",
		"TRIGGER:-PT10M",
		"DESCRIPTION:Join call",
		"END:VALARM",
		"END:VEVENT",
		"BEGIN:VEVENT",
		"UID:e2",
		"SUMMARY:Double Alert",
		"DTSTART:20260302T100000Z",
		"DTEND:20260302T110000Z",
		"BEGIN:VALARM",
		"ACTION:DISPLAY",
		"TRIGGER:-P1D",
		"END:VALARM",
		"BEGIN:VALARM",
		"ACTION:EMAIL",
		"TRIGGER;VALUE=DATE-TIME:20260302T094500Z",
		"ATTENDEE:mailto:team@example.com",
		"END:VALARM",
		"END:VEVENT",
		"END:VCALENDAR",
	}, "\r\n")
	if err := os.WriteFile(icsPath, []byte(icsBody), 0644); err != nil {
		t.Fatal(err)
	}

	t.Run("parent-only filter using sub.VALARM.count keeps parent rows without flattening", func(t *testing.T) {
		code, stdout, stderr := runICalCLI(t, []string{
			"-input-type", "ical", "-input", icsPath,
			"-parser", "basic", "-output-type", "table",
			"filter", "sub.VALARM.count", "gt", ".1",
			"into", "table", "p.SUMMARY", "sub.VALARM.count", "sub.VALARM[0].p.ACTION",
		})
		if code != 0 {
			t.Fatalf("expected exit 0, got %d, stderr=%q", code, stderr)
		}
		if !strings.Contains(stdout, "Double Alert") || !strings.Contains(stdout, "DISPLAY") {
			t.Fatalf("expected Double Alert row, got %q", stdout)
		}
		if strings.Contains(stdout, "Ten Minute Standby") || strings.Contains(stdout, "No Alarm") {
			t.Fatalf("unexpected non-matching events in output: %q", stdout)
		}
	})

	t.Run("explicit expand flattens VALARM rows while preserving parent summary and trigger metadata", func(t *testing.T) {
		code, stdout, stderr := runICalCLI(t, []string{
			"-input-type", "ical", "-input", icsPath,
			"-parser", "basic", "-output-type", "csv",
			"expand", "sub.VALARM",
			"filter", "child.p.ACTION", "eq", ".EMAIL",
			"into", "table", "parent.p.SUMMARY", "child.p.ACTION", "child.p.TRIGGER", "child.p.TRIGGER.type",
		})
		if code != 0 {
			t.Fatalf("expected exit 0, got %d, stderr=%q", code, stderr)
		}
		if !strings.Contains(stdout, "Double Alert,EMAIL,20260302T094500Z,absolute") {
			t.Fatalf("unexpected expanded CSV stdout: %q", stdout)
		}
		if strings.Contains(stdout, "No Alarm") || strings.Contains(stdout, "Ten Minute Standby") {
			t.Fatalf("unexpected rows in filtered expand output: %q", stdout)
		}
	})

	t.Run("describe reports nested VALARM paths", func(t *testing.T) {
		code, stdout, stderr := runICalCLI(t, []string{
			"-input-type", "ical", "-input", icsPath, "-describe",
		})
		if code != 0 {
			t.Fatalf("expected exit 0, got %d, stderr=%q", code, stderr)
		}
		if !strings.Contains(stdout, "sub.VALARM.count") || !strings.Contains(stdout, "sub.VALARM[0].p.ACTION") {
			t.Fatalf("expected -describe output to include nested VALARM expressions, got %q", stdout)
		}
	})
}
