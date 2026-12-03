package icaldata_test

import (
	"pimtrace"
	"pimtrace/ast"
	"pimtrace/dataformats"
	"pimtrace/dataformats/icaldata"
	"strings"
	"testing"
	"time"

	"github.com/arran4/go-evaluator"
)

const nestedAlarmsICS = `BEGIN:VCALENDAR
VERSION:2.0
PRODID:-//example//alarms//EN
BEGIN:VEVENT
UID:evt-no-alarm
SUMMARY:Quiet Meeting
DTSTART:20260301T090000Z
DTEND:20260301T100000Z
END:VEVENT
BEGIN:VEVENT
UID:evt-one-alarm
SUMMARY:Single Reminder Event
DTSTART:20260301T110000Z
DTEND:20260301T120000Z
BEGIN:VALARM
ACTION:DISPLAY
TRIGGER:-PT15M
DESCRIPTION:Starts in 15 minutes
END:VALARM
END:VEVENT
BEGIN:VEVENT
UID:evt-multi-alarm
SUMMARY:Multi Reminder Event
DTSTART:20260302T140000Z
DTEND:20260302T150000Z
BEGIN:VALARM
ACTION:DISPLAY
TRIGGER:-P1D
SUMMARY:Day before
DESCRIPTION:Prep slides
DURATION:PT15M
REPEAT:2
END:VALARM
BEGIN:VALARM
ACTION:EMAIL
TRIGGER;VALUE=DATE-TIME:20260302T134500Z
SUMMARY:Absolute Email Alert
DESCRIPTION:Email reminder
ATTENDEE:mailto:alice@example.com
ATTENDEE:mailto:bob@example.com
END:VALARM
BEGIN:X-NESTED-NOTE
X-INFO:custom-nested-value
END:X-NESTED-NOTE
END:VEVENT
BEGIN:VTODO
UID:todo-with-alarm
SUMMARY:Submit Report
DUE:20260303T170000Z
BEGIN:VALARM
ACTION:AUDIO
TRIGGER:-PT10M
END:VALARM
END:VTODO
END:VCALENDAR`

func TestICalData_NestedSubcomponentsAndLookup(t *testing.T) {
	entries, err := icaldata.ReadICalStream(strings.NewReader(nestedAlarmsICS), "ical", "alarms.ics")
	if err != nil {
		t.Fatalf("ReadICalStream failed: %v", err)
	}
	if len(entries) != 4 {
		t.Fatalf("expected 4 parent entries (no silent flattening), got %d", len(entries))
	}

	quiet, one, multi, todo := entries[0], entries[1], entries[2], entries[3]

	// 1. Counts on 0, 1, multiple alarms and unknown nested subcomponents
	checkInt := func(entry pimtrace.Entry, path string, want int) {
		t.Helper()
		v, err := ast.ResolveEntryPath(entry, path)
		if err != nil {
			t.Fatalf("ResolveEntryPath(%q) error: %v", path, err)
		}
		if iv := v.Integer(); iv == nil || *iv != want {
			t.Fatalf("ResolveEntryPath(%q) = %v, want %d", path, v, want)
		}
	}
	checkInt(quiet, "sub.VALARM.count", 0)
	checkInt(one, "sub.VALARM.count", 1)
	checkInt(multi, "sub.VALARM.count", 2)
	checkInt(multi, "sub.count", 3) // 2 VALARMs + 1 X-NESTED-NOTE
	checkInt(todo, "sub.VALARM.count", 1)

	// 2. Lookup indexing across ordered subcomponents + parent identity preservation
	checkStr := func(entry pimtrace.Entry, path, want string) {
		t.Helper()
		v, err := ast.ResolveEntryPath(entry, path)
		if err != nil {
			t.Fatalf("ResolveEntryPath(%q) error: %v", path, err)
		}
		if v.String() != want {
			t.Fatalf("ResolveEntryPath(%q) = %q, want %q", path, v.String(), want)
		}
	}
	checkStr(multi, "sub.VALARM[0].p.ACTION", "DISPLAY")
	checkStr(multi, "sub.VALARM[0].p.TRIGGER", "-P1D")
	checkStr(multi, "sub.VALARM[0].p.TRIGGER.type", "relative")
	checkStr(multi, "sub.VALARM[0].p.DURATION", "PT15M")
	checkStr(multi, "sub.VALARM[0].p.REPEAT", "2")
	checkStr(multi, "sub.VALARM[-1].p.ACTION", "EMAIL")
	checkStr(multi, "sub.VALARM[-1].p.TRIGGER", "20260302T134500Z")
	checkStr(multi, "sub.VALARM[-1].p.TRIGGER.type", "absolute")
	checkStr(multi, "sub.VALARM[-1].p.ATTENDEE[0]", "mailto:alice@example.com")
	checkStr(multi, "sub.VALARM[-1].p.ATTENDEE[1]", "mailto:bob@example.com")
	checkStr(multi, "sub.VALARM[-1].parent.p.SUMMARY", "Multi Reminder Event")
	checkStr(multi, "sub.X-NESTED-NOTE[0].p.X-INFO", "custom-nested-value")
	checkStr(todo, "sub.VALARM[0].parent.component", "VTODO")
	checkStr(todo, "sub.VALARM[0].p.TRIGGER", "-PT10M")

	// 3. Absolute trigger carries parsed time.Time while relative trigger has nil Time()
	relVal, err := ast.ResolveEntryPath(multi, "sub.VALARM[0].p.TRIGGER")
	if err != nil || relVal.Time() != nil {
		t.Fatalf("expected nil Time() for relative trigger, got (%v, %v)", relVal.Time(), err)
	}
	absVal, err := ast.ResolveEntryPath(multi, "sub.VALARM[-1].p.TRIGGER")
	if err != nil || absVal.Time() == nil {
		t.Fatalf("expected non-nil Time() for absolute trigger, got (%v, %v)", absVal, err)
	}
	wantAbs := time.Date(2026, 3, 2, 13, 45, 0, 0, time.UTC)
	if !absVal.Time().Equal(wantAbs) {
		t.Fatalf("absolute trigger Time() = %v, want %v", absVal.Time(), wantAbs)
	}

	// 4. Schema discovery surfaces nested subcomponent paths
	descs := dataformats.Describe(icaldata.Data(entries), 100)
	var hasValarmCount, hasTriggerType bool
	for _, d := range descs {
		if d.Expression == "sub.VALARM.count" {
			hasValarmCount = true
		}
		if d.Expression == "sub.VALARM[0].p.TRIGGER.type" {
			hasTriggerType = true
		}
	}
	if !hasValarmCount || !hasTriggerType {
		t.Fatalf("expected Describe to surface sub.VALARM.count and sub.VALARM[0].p.TRIGGER.type, got %#v", descs)
	}

	// 5. Explicit expand preserves cardinality (0+1+2+1 = 4 VALARM rows) and parent identity
	exp := &ast.ExpandTransformer{Expression: ast.EntryExpression("sub.VALARM")}
	expanded, err := exp.Execute(icaldata.Data(entries), &evaluator.Context{})
	if err != nil {
		t.Fatalf("ExpandTransformer.Execute failed: %v", err)
	}
	if expanded.Len() != 4 {
		t.Fatalf("expected 4 expanded VALARM rows (0+1+2+1), got %d", expanded.Len())
	}
	checkStr(expanded.Entry(0), "parent.p.SUMMARY", "Single Reminder Event")
	checkStr(expanded.Entry(0), "child.p.ACTION", "DISPLAY")
	checkStr(expanded.Entry(1), "parent.p.SUMMARY", "Multi Reminder Event")
	checkStr(expanded.Entry(1), "child_index", "0")
	checkStr(expanded.Entry(1), "child.p.TRIGGER.type", "relative")
	checkStr(expanded.Entry(2), "parent.p.SUMMARY", "Multi Reminder Event")
	checkStr(expanded.Entry(2), "child_index", "1")
	checkStr(expanded.Entry(2), "child.p.ACTION", "EMAIL")
	checkStr(expanded.Entry(2), "child.p.TRIGGER.type", "absolute")
	checkStr(expanded.Entry(3), "parent.component", "VTODO")
	checkStr(expanded.Entry(3), "parent.p.SUMMARY", "Submit Report")
}
