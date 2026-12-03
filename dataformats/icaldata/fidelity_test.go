package icaldata_test

import (
	"bytes"
	"pimtrace"
	"pimtrace/ast"
	"pimtrace/dataformats/icaldata"
	"strings"
	"testing"

	ics "github.com/arran4/golang-ical"
	"github.com/arran4/go-evaluator"
)

const richFidelityICS = `BEGIN:VCALENDAR
VERSION:2.0
PRODID:-//ExampleCorp//CalendarApp//EN
CALSCALE:GREGORIAN
X-WR-CALNAME:Engineering Milestones
BEGIN:VTIMEZONE
TZID:America/New_York
BEGIN:STANDARD
DTSTART:19701101T020000
TZOFFSETFROM:-0400
TZOFFSETTO:-0500
TZNAME:EST
END:STANDARD
BEGIN:DAYLIGHT
DTSTART:19700308T020000
TZOFFSETFROM:-0500
TZOFFSETTO:-0400
TZNAME:EDT
END:DAYLIGHT
END:VTIMEZONE
BEGIN:VEVENT
UID:keep-me
SUMMARY:Timezone Sync
DTSTART;TZID=America/New_York:20260115T100000
DTEND;TZID=America/New_York:20260115T110000
CATEGORIES:WORK
CATEGORIES:PLANNING
ATTENDEE:mailto:a@example.com
ATTENDEE:mailto:b@example.com
BEGIN:VALARM
ACTION:DISPLAY
TRIGGER:-PT15M
DESCRIPTION:Soon
END:VALARM
END:VEVENT
BEGIN:VEVENT
UID:drop-me
SUMMARY:Excluded Lunch
DTSTART;TZID=America/New_York:20260115T120000
DTEND;TZID=America/New_York:20260115T130000
END:VEVENT
BEGIN:X-VENDOR-CONFIG
UID:vendor-1
X-FEATURE-FLAG:enabled
END:X-VENDOR-CONFIG
END:VCALENDAR`

func TestICalNativeFidelity_RoundTripPreservesMetadataTimezonesAlarmsAndPassthrough(t *testing.T) {
	entries, err := icaldata.ReadICalStream(strings.NewReader(richFidelityICS), "ical", "rich.ics")
	if err != nil {
		t.Fatalf("ReadICalStream: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("expected 2 standard VEVENT entries, got %d", len(entries))
	}

	// Filter to keep only UID=keep-me (excluding drop-me)
	q := &evaluator.Query{
		Expression: &evaluator.ComparisonExpression{
			Operation: "eq",
			LHS:       ast.EntryExpression("p.SUMMARY"),
			RHS:       ast.ConstantExpression("Timezone Sync"),
		},
	}
	filtered, err := ast.Filter(icaldata.Data(entries), q, &evaluator.Context{})
	if err != nil {
		t.Fatalf("Filter: %v", err)
	}
	if filtered.Len() != 1 {
		t.Fatalf("expected 1 surviving event, got %d", filtered.Len())
	}

	var out bytes.Buffer
	outData := filtered.(icaldata.Data)
	if err := outData.WriteICalStream(&out, "-"); err != nil {
		t.Fatalf("WriteICalStream: %v", err)
	}

	exported := out.String()
	// Absent METHOD must stay absent (must NOT fabricate METHOD:REQUEST)
	if strings.Contains(exported, "METHOD:") {
		t.Fatalf("expected absent METHOD to remain absent, got:\n%s", exported)
	}

	// Re-parse exported .ics semantically using golang-ical
	roundTripped, err := ics.ParseCalendar(strings.NewReader(exported))
	if err != nil {
		t.Fatalf("re-parse exported calendar: %v\n%s", err, exported)
	}

	calProps := map[string]string{}
	for _, p := range roundTripped.CalendarProperties {
		calProps[p.IANAToken] = p.Value
	}
	if calProps["PRODID"] != "-//ExampleCorp//CalendarApp//EN" {
		t.Errorf("PRODID lost/changed: %q", calProps["PRODID"])
	}
	if calProps["X-WR-CALNAME"] != "Engineering Milestones" {
		t.Errorf("X-WR-CALNAME lost: %q", calProps["X-WR-CALNAME"])
	}
	if calProps["CALSCALE"] != "GREGORIAN" {
		t.Errorf("CALSCALE lost: %q", calProps["CALSCALE"])
	}

	var tzCount, evCount, extCount int
	for _, comp := range roundTripped.Components {
		switch c := comp.(type) {
		case *ics.VTimezone:
			tzCount++
		case *ics.VEvent:
			evCount++
			if c.Id() != "keep-me" {
				t.Errorf("unexpected surviving event UID %q (filtered event resurrected?)", c.Id())
			}
			startAt, err := c.GetStartAt()
			if err != nil {
				t.Fatalf("round-tripped VTIMEZONE/TZID GetStartAt failed: %v", err)
			}
			// 2026-01-15 10:00 EST (-0500) == 15:00 UTC
			if startAt.UTC().Format("2006-01-02 15:04") != "2026-01-15 15:00" {
				t.Errorf("GetStartAt UTC = %s, want 2026-01-15 15:00", startAt.UTC().Format("2006-01-02 15:04"))
			}
			if len(c.SubComponents()) != 1 {
				t.Errorf("expected 1 nested VALARM preserved, got %d", len(c.SubComponents()))
			}
		case *ics.GeneralComponent:
			extCount++
			if c.Token != "X-VENDOR-CONFIG" {
				t.Errorf("unexpected passthrough token %q", c.Token)
			}
		}
	}
	if tzCount != 1 || evCount != 1 || extCount != 1 {
		t.Fatalf("unexpected component counts tz=%d ev=%d ext=%d\n%s", tzCount, evCount, extCount, exported)
	}

	// Re-read exported through pimtrace to confirm repeated properties survive cleanly
	reEntries, err := icaldata.ReadICalStream(strings.NewReader(exported), "ical", "out.ics")
	if err != nil {
		t.Fatalf("re-ReadICalStream: %v", err)
	}
	att, err := reEntries[0].Get("p.ATTENDEE")
	if err != nil || att.Type() != pimtrace.Array || len(att.Array()) != 2 {
		t.Fatalf("expected 2 repeated ATTENDEEs preserved, got (%v, %v)", att, err)
	}
	cats, err := reEntries[0].Get("p.CATEGORIES")
	if err != nil || cats.Type() != pimtrace.Array || len(cats.Array()) != 2 {
		t.Fatalf("expected 2 repeated CATEGORIES preserved, got (%v, %v)", cats, err)
	}
}

func TestICalNativeFidelity_ExplicitMethodAndIncludeGenericNoDuplication(t *testing.T) {
	src := `BEGIN:VCALENDAR
VERSION:2.0
PRODID:-//Test//Publish//EN
METHOD:PUBLISH
BEGIN:VEVENT
UID:e1
SUMMARY:Invite
DTSTART:20260401T090000Z
END:VEVENT
BEGIN:X-CUSTOM
UID:x1
SUMMARY:Keep Ext
END:X-CUSTOM
BEGIN:X-CUSTOM
UID:x2
SUMMARY:Drop Ext
END:X-CUSTOM
END:VCALENDAR`

	entries, err := icaldata.ReadICalStream(strings.NewReader(src), "ical", "publish.ics", pimtrace.IncludeGenericComponents(true))
	if err != nil {
		t.Fatalf("ReadICalStream: %v", err)
	}
	if len(entries) != 3 {
		t.Fatalf("expected 3 rows with -include-generic, got %d", len(entries))
	}
	// Filter to keep only e1 and x1 (dropping x2)
	selected := icaldata.Data{entries[0], entries[1]}
	var out bytes.Buffer
	if err := selected.WriteICalStream(&out, "-"); err != nil {
		t.Fatalf("WriteICalStream: %v", err)
	}
	exported := out.String()
	if !strings.Contains(exported, "METHOD:PUBLISH") {
		t.Fatalf("expected original METHOD:PUBLISH preserved, got:\n%s", exported)
	}
	if strings.Contains(exported, "UID:x2") {
		t.Fatalf("filtered-out X-CUSTOM x2 should not be resurrected:\n%s", exported)
	}
	if strings.Count(exported, "BEGIN:X-CUSTOM") != 1 {
		t.Fatalf("expected exactly 1 X-CUSTOM (no duplication), got:\n%s", exported)
	}
}

func TestICalNativeFidelity_ConflictingSourcesReturnControlledError(t *testing.T) {
	calA := `BEGIN:VCALENDAR
VERSION:2.0
PRODID:-//A//EN
METHOD:PUBLISH
BEGIN:VEVENT
UID:a1
SUMMARY:A
END:VEVENT
END:VCALENDAR`
	calB := `BEGIN:VCALENDAR
VERSION:2.0
PRODID:-//B//EN
METHOD:CANCEL
BEGIN:VEVENT
UID:b1
SUMMARY:B
END:VEVENT
END:VCALENDAR`

	eA, err := icaldata.ReadICalStream(strings.NewReader(calA), "ical", "a.ics")
	if err != nil {
		t.Fatal(err)
	}
	eB, err := icaldata.ReadICalStream(strings.NewReader(calB), "ical", "b.ics")
	if err != nil {
		t.Fatal(err)
	}
	combined := icaldata.Data{eA[0], eB[0]}
	var out bytes.Buffer
	err = combined.WriteICalStream(&out, "-")
	if err == nil || !strings.Contains(err.Error(), "conflicting calendar") {
		t.Fatalf("expected conflicting metadata error, got %v", err)
	}
}
