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

func TestICalNativeFidelity_RowIndependentMetadataZeroRows(t *testing.T) {
	t.Run("filter excluding every ordinary event preserves calendar metadata, VTIMEZONE, and passthrough extensions without resurrecting filtered events", func(t *testing.T) {
		collector := &icaldata.SourceMetadataCollector{}
		entries, err := icaldata.ReadICalStream(strings.NewReader(richFidelityICS), "ical", "rich.ics", collector)
		if err != nil {
			t.Fatalf("ReadICalStream: %v", err)
		}
		calData := &icaldata.CalendarData{Entries: entries, Sources: collector.Sources}

		q := &evaluator.Query{
			Expression: &evaluator.ComparisonExpression{
				Operation: "eq",
				LHS:       ast.EntryExpression("p.SUMMARY"),
				RHS:       ast.ConstantExpression("NoSuchEventSummary"),
			},
		}
		filtered, err := ast.Filter(calData, q, &evaluator.Context{})
		if err != nil {
			t.Fatalf("Filter: %v", err)
		}
		if filtered.Len() != 0 {
			t.Fatalf("expected 0 surviving events, got %d", filtered.Len())
		}

		outData := filtered.(*icaldata.CalendarData)
		var out bytes.Buffer
		if err := outData.WriteICalStream(&out, "-"); err != nil {
			t.Fatalf("WriteICalStream: %v", err)
		}
		exported := out.String()
		for _, want := range []string{"PRODID:-//ExampleCorp//CalendarApp//EN", "X-WR-CALNAME:Engineering Milestones", "BEGIN:VTIMEZONE", "TZID:America/New_York", "BEGIN:X-VENDOR-CONFIG"} {
			if !strings.Contains(exported, want) {
				t.Errorf("zero-row export missing %q:\n%s", want, exported)
			}
		}
		if strings.Contains(exported, "BEGIN:VEVENT") {
			t.Fatalf("filtered-out VEVENT resurrected in zero-row export:\n%s", exported)
		}
	})

	t.Run("extension-only calendar preserves metadata and extension component", func(t *testing.T) {
		extOnly := `BEGIN:VCALENDAR
VERSION:2.0
PRODID:-//Vendor//ExtOnly//EN
X-WR-CALNAME:Extensions
BEGIN:X-VENDOR-FLAG
UID:ext-only-1
X-VAL:true
END:X-VENDOR-FLAG
END:VCALENDAR`
		collector := &icaldata.SourceMetadataCollector{}
		entries, err := icaldata.ReadICalStream(strings.NewReader(extOnly), "ical", "ext.ics", collector)
		if err != nil {
			t.Fatalf("ReadICalStream: %v", err)
		}
		if len(entries) != 0 {
			t.Fatalf("expected 0 default rows, got %d", len(entries))
		}
		cd := &icaldata.CalendarData{Entries: entries, Sources: collector.Sources}
		var out bytes.Buffer
		if err := cd.WriteICalStream(&out, "-"); err != nil {
			t.Fatalf("WriteICalStream: %v", err)
		}
		exported := out.String()
		for _, want := range []string{"PRODID:-//Vendor//ExtOnly//EN", "X-WR-CALNAME:Extensions", "BEGIN:X-VENDOR-FLAG", "UID:ext-only-1"} {
			if !strings.Contains(exported, want) {
				t.Errorf("extension-only export missing %q:\n%s", want, exported)
			}
		}
	})

	t.Run("timezone/metadata-only calendar preserves properties and VTIMEZONE", func(t *testing.T) {
		tzOnly := `BEGIN:VCALENDAR
VERSION:2.0
PRODID:-//TZ//Only//EN
CALSCALE:GREGORIAN
X-WR-CALNAME:Timezone Definitions
BEGIN:VTIMEZONE
TZID:UTC
BEGIN:STANDARD
DTSTART:19700101T000000
TZOFFSETFROM:+0000
TZOFFSETTO:+0000
TZNAME:UTC
END:STANDARD
END:VTIMEZONE
END:VCALENDAR`
		collector := &icaldata.SourceMetadataCollector{}
		entries, err := icaldata.ReadICalStream(strings.NewReader(tzOnly), "ical", "tz.ics", collector)
		if err != nil {
			t.Fatalf("ReadICalStream: %v", err)
		}
		if len(entries) != 0 {
			t.Fatalf("expected 0 rows, got %d", len(entries))
		}
		cd := &icaldata.CalendarData{Entries: entries, Sources: collector.Sources}
		var out bytes.Buffer
		if err := cd.WriteICalStream(&out, "-"); err != nil {
			t.Fatalf("WriteICalStream: %v", err)
		}
		exported := out.String()
		for _, want := range []string{"PRODID:-//TZ//Only//EN", "X-WR-CALNAME:Timezone Definitions", "BEGIN:VTIMEZONE", "TZID:UTC"} {
			if !strings.Contains(exported, want) {
				t.Errorf("tz-only export missing %q:\n%s", want, exported)
			}
		}
	})

	t.Run("multiple calendars compatible vs conflicting metadata", func(t *testing.T) {
		compatA := `BEGIN:VCALENDAR
VERSION:2.0
PRODID:-//Shared//Cal//EN
X-WR-CALNAME:Team
BEGIN:VEVENT
UID:e-1
SUMMARY:Event 1
END:VEVENT
END:VCALENDAR`
		compatB := `BEGIN:VCALENDAR
VERSION:2.0
PRODID:-//Shared//Cal//EN
X-WR-CALNAME:Team
BEGIN:X-NOTE
UID:note-1
END:X-NOTE
END:VCALENDAR`
		cA := &icaldata.SourceMetadataCollector{}
		eA, err := icaldata.ReadICalStream(strings.NewReader(compatA), "ical", "a.ics", cA)
		if err != nil {
			t.Fatal(err)
		}
		cB := &icaldata.SourceMetadataCollector{}
		eB, err := icaldata.ReadICalStream(strings.NewReader(compatB), "ical", "b.ics", cB)
		if err != nil {
			t.Fatal(err)
		}
		combined := &icaldata.CalendarData{
			Entries: append(append([]*icaldata.ICalWithSource(nil), eA...), eB...),
			Sources: append(append([]*icaldata.SourceCalendarMetadata(nil), cA.Sources...), cB.Sources...),
		}
		var out bytes.Buffer
		if err := combined.WriteICalStream(&out, "-"); err != nil {
			t.Fatalf("compatible calendars failed: %v", err)
		}
		if !strings.Contains(out.String(), "BEGIN:X-NOTE") || !strings.Contains(out.String(), "SUMMARY:Event 1") {
			t.Errorf("expected merged event and extension:\n%s", out.String())
		}

		conflictB := strings.ReplaceAll(compatB, "X-WR-CALNAME:Team", "X-WR-CALNAME:Other")
		cBad := &icaldata.SourceMetadataCollector{}
		if _, err := icaldata.ReadICalStream(strings.NewReader(conflictB), "ical", "bad.ics", cBad); err != nil {
			t.Fatal(err)
		}
		conflicting := &icaldata.CalendarData{
			Entries: eA,
			Sources: append(append([]*icaldata.SourceCalendarMetadata(nil), cA.Sources...), cBad.Sources...),
		}
		var badOut bytes.Buffer
		if err := conflicting.WriteICalStream(&badOut, "-"); err == nil || !strings.Contains(err.Error(), "conflicting calendar X-WR-CALNAME") {
			t.Fatalf("expected X-WR-CALNAME conflict error, got %v", err)
		}
	})

	t.Run("multiple calendars identical VTIMEZONE deduplicated vs conflicting VTIMEZONE rejected", func(t *testing.T) {
		cal1 := `BEGIN:VCALENDAR
VERSION:2.0
PRODID:-//Shared//TZ//EN
BEGIN:VTIMEZONE
TZID:Australia/Melbourne
BEGIN:STANDARD
DTSTART:19700405T030000
TZOFFSETFROM:+1100
TZOFFSETTO:+1000
TZNAME:AEST
END:STANDARD
END:VTIMEZONE
BEGIN:VEVENT
UID:mel-1
SUMMARY:One
END:VEVENT
END:VCALENDAR`
		calSameTZ := strings.ReplaceAll(cal1, "mel-1", "mel-2")
		calDiffTZ := strings.ReplaceAll(calSameTZ, "TZOFFSETTO:+1000", "TZOFFSETTO:+0900")

		c1, c2, c3 := &icaldata.SourceMetadataCollector{}, &icaldata.SourceMetadataCollector{}, &icaldata.SourceMetadataCollector{}
		e1, err := icaldata.ReadICalStream(strings.NewReader(cal1), "ical", "1.ics", c1)
		if err != nil {
			t.Fatal(err)
		}
		e2, err := icaldata.ReadICalStream(strings.NewReader(calSameTZ), "ical", "2.ics", c2)
		if err != nil {
			t.Fatal(err)
		}
		e3, err := icaldata.ReadICalStream(strings.NewReader(calDiffTZ), "ical", "3.ics", c3)
		if err != nil {
			t.Fatal(err)
		}

		sameCD := &icaldata.CalendarData{
			Entries: append(append([]*icaldata.ICalWithSource(nil), e1...), e2...),
			Sources: append(c1.Sources, c2.Sources...),
		}
		var out bytes.Buffer
		if err := sameCD.WriteICalStream(&out, "-"); err != nil {
			t.Fatalf("identical VTIMEZONE failed: %v", err)
		}
		if got := strings.Count(out.String(), "BEGIN:VTIMEZONE"); got != 1 {
			t.Errorf("expected identical VTIMEZONE deduplicated to 1 block, got %d\n%s", got, out.String())
		}

		diffCD := &icaldata.CalendarData{
			Entries: append(append([]*icaldata.ICalWithSource(nil), e1...), e3...),
			Sources: append(c1.Sources, c3.Sources...),
		}
		var errOut bytes.Buffer
		if err := diffCD.WriteICalStream(&errOut, "-"); err == nil || !strings.Contains(err.Error(), "conflicting VTIMEZONE definition") {
			t.Fatalf("expected conflicting VTIMEZONE error, got %v", err)
		}
	})

	t.Run("explicit include-generic with filter keeps matching extension and never resurrects filtered-out generic or ordinary rows", func(t *testing.T) {
		src := `BEGIN:VCALENDAR
VERSION:2.0
PRODID:-//Test//GenericFilter//EN
X-WR-CALNAME:GenCal
BEGIN:VEVENT
UID:ev-drop
SUMMARY:Dropped Event
END:VEVENT
BEGIN:X-KEEP
UID:xk-1
SUMMARY:Keep Me
END:X-KEEP
BEGIN:X-DROP
UID:xd-1
SUMMARY:Drop Me
END:X-DROP
END:VCALENDAR`
		collector := &icaldata.SourceMetadataCollector{}
		entries, err := icaldata.ReadICalStream(strings.NewReader(src), "ical", "gen.ics", pimtrace.IncludeGenericComponents(true), collector)
		if err != nil {
			t.Fatal(err)
		}
		cd := &icaldata.CalendarData{Entries: entries, Sources: collector.Sources}
		q := &evaluator.Query{
			Expression: &evaluator.ComparisonExpression{
				Operation: "eq",
				LHS:       ast.EntryExpression("component"),
				RHS:       ast.ConstantExpression("X-KEEP"),
			},
		}
		filtered, err := ast.Filter(cd, q, &evaluator.Context{})
		if err != nil {
			t.Fatalf("Filter: %v", err)
		}
		if filtered.Len() != 1 {
			t.Fatalf("expected 1 surviving X-KEEP entry, got %d", filtered.Len())
		}
		var out bytes.Buffer
		if err := filtered.(*icaldata.CalendarData).WriteICalStream(&out, "-"); err != nil {
			t.Fatalf("WriteICalStream: %v", err)
		}
		exported := out.String()
		if !strings.Contains(exported, "BEGIN:X-KEEP") || !strings.Contains(exported, "X-WR-CALNAME:GenCal") {
			t.Errorf("expected X-KEEP and metadata in export:\n%s", exported)
		}
		for _, forbidden := range []string{"BEGIN:VEVENT", "BEGIN:X-DROP", "Drop Me", "Dropped Event"} {
			if strings.Contains(exported, forbidden) {
				t.Errorf("forbidden filtered-out element %q resurrected:\n%s", forbidden, exported)
			}
		}
	})
}
