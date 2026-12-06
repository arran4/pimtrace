package main_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"os/exec"
)

func TestPortalStartHereExamples(t *testing.T) {
	dir := t.TempDir()
	ext := ""
	if runtime.GOOS == "windows" {
		ext = ".exe"
	}

	csvBin := filepath.Join(dir, "csvtrace"+ext)
	mailBin := filepath.Join(dir, "mailtrace"+ext)
	icalBin := filepath.Join(dir, "icaltrace"+ext)

	if err := exec.Command("go", "build", "-o", csvBin, "../../cmd/csvtrace").Run(); err != nil {
		t.Fatalf("build csvtrace: %v", err)
	}
	if err := exec.Command("go", "build", "-o", mailBin, "../../cmd/mailtrace").Run(); err != nil {
		t.Fatalf("build mailtrace: %v", err)
	}
	if err := exec.Command("go", "build", "-o", icalBin, "../../cmd/icaltrace").Run(); err != nil {
		t.Fatalf("build icaltrace: %v", err)
	}

	csvFix := filepath.Join(dir, "expenses.csv")
	if err := os.WriteFile(csvFix, []byte("Date,Category,Amount\n2026-01-10,Food,25\n2026-01-11,Transport,45\n2026-01-12,Food,15\n"), 0644); err != nil {
		t.Fatal(err)
	}
	mboxFix := filepath.Join(dir, "inbox.mbox")
	mboxContent := strings.Join([]string{
		"From alice@example.com Mon Jan 12 09:00:00 2026",
		"From: alice@example.com",
		"To: team@example.com",
		"Subject: Weekly Notes",
		"Date: Mon, 12 Jan 2026 09:00:00 +0000",
		"",
		"First message body.",
		"",
		"From bob@example.com Mon Jan 12 10:00:00 2026",
		"From: bob@example.com",
		"To: team@example.com",
		"Subject: Release Checklist",
		"Date: Mon, 12 Jan 2026 10:00:00 +0000",
		"",
		"Second message body.",
		"",
	}, "\n")
	if err := os.WriteFile(mboxFix, []byte(mboxContent), 0644); err != nil {
		t.Fatal(err)
	}
	icsFix := filepath.Join(dir, "calendar.ics")
	icsContent := strings.Join([]string{
		"BEGIN:VCALENDAR",
		"VERSION:2.0",
		"PRODID:-//Example//Schedule//EN",
		"BEGIN:VEVENT",
		"UID:evt-1",
		"SUMMARY:Team Standup",
		"DTSTART:20260112T090000Z",
		"DTEND:20260112T093000Z",
		"END:VEVENT",
		"BEGIN:VEVENT",
		"UID:evt-2",
		"SUMMARY:Lunch Break",
		"DTSTART:20260112T120000Z",
		"DTEND:20260112T130000Z",
		"END:VEVENT",
		"END:VCALENDAR",
		"",
	}, "\r\n")
	if err := os.WriteFile(icsFix, []byte(icsContent), 0644); err != nil {
		t.Fatal(err)
	}

	// 1. Start Here CSV example
	out := runCmd(t, csvBin, []string{"-input", csvFix, "-input-type", "csv", "-parser", "basic", "-output-type", "table", "filter", "c.Category", "eq", ".Food", "into", "table", "c.Date", "c.Amount"})
	if !strings.Contains(out, "2026-01-10") || !strings.Contains(out, "25") || !strings.Contains(out, "15") {
		t.Errorf("unexpected csv portal output: %s", out)
	}

	// 2. Start Here Mail summary example
	out = runCmd(t, mailBin, []string{"-input", mboxFix, "-input-type", "mbox", "-parser", "basic", "-output-type", "table", "into", "summary", "h.From", "calculate", "f.count"})
	if !strings.Contains(out, "alice@example.com") || !strings.Contains(out, "bob@example.com") {
		t.Errorf("unexpected mail portal output: %s", out)
	}

	// 3. Start Here iCal CSV export example
	out = runCmd(t, icalBin, []string{"-input", icsFix, "-input-type", "ical", "-parser", "basic", "-output-type", "csv", "filter", "p.SUMMARY", "contains", ".Standup", "into", "table", "p.DTSTART", "p.SUMMARY"})
	if strings.TrimSpace(out) != "DTSTART,SUMMARY\n20260112T090000Z,Team Standup" {
		t.Errorf("unexpected ical portal output: %q", out)
	}

	// 4. Verify in-review PR forest guide does not claim unreleased features are on main
	guideBytes, err := os.ReadFile(filepath.Join("..", "..", "docs", "content", "docs", "guides", "upcoming-pr-forest.md"))
	if err != nil {
		t.Fatalf("read upcoming-pr-forest.md: %v", err)
	}
	guide := string(guideBytes)
	if !strings.Contains(guide, "In Review") || !strings.Contains(guide, "Not Yet Released on `main`") {
		t.Errorf("upcoming-pr-forest.md missing required In Review / Not Yet Released disclaimer")
	}
}
