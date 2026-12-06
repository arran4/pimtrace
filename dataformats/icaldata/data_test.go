package icaldata

import (
	_ "embed"
	"path/filepath"
	"pimtrace"
	"reflect"
	"strings"
	"testing"

	ics "github.com/arran4/golang-ical"
)

//go:embed testdata/tz.ics
var tzRegressionICS string

func TestICalWithSourceGetSize(t *testing.T) {
	cb := &ics.ComponentBase{
		Properties: []ics.IANAProperty{
			{BaseProperty: ics.BaseProperty{IANAToken: "SUMMARY"}},
			{BaseProperty: ics.BaseProperty{IANAToken: "LOCATION"}},
		},
	}
	ic := &ICalWithSource{ComponentBase: cb, Header: map[string]int{"SUMMARY": 0, "LOCATION": 1}}
	v, err := ic.Get("sz")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	i := v.Integer()
	if i == nil || *i != 2 {
		t.Fatalf("expected 2, got %v", v)
	}
}

func TestICalWithSource_Self(t *testing.T) {
	r := &ICalWithSource{}
	if r.Self() != r {
		t.Errorf("Self() didn't return same pointer")
	}
}

func TestICalWithSource_HeadersStringArray(t *testing.T) {
	r := &ICalWithSource{
		Header: map[string]int{"SUMMARY": 0, "DTSTART": 1},
	}
	res := r.HeadersStringArray()
	if len(res) != 2 {
		t.Errorf("HeadersStringArray() returned wrong length")
	}
}

func TestICalWithSource_StringArray(t *testing.T) {
	cb := &ics.ComponentBase{
		Properties: []ics.IANAProperty{
			{BaseProperty: ics.BaseProperty{IANAToken: string(ics.PropertySummary), Value: "Meeting"}},
			{BaseProperty: ics.BaseProperty{IANAToken: string(ics.PropertyDtstart), Value: "20231027T100000Z"}},
		},
	}

	r := &ICalWithSource{
		Header:        map[string]int{"SUMMARY": 0, "DTSTART": 1},
		ComponentBase: cb,
	}

	res := r.StringArray([]string{"SUMMARY", "NONEXISTENT", "DTSTART"})
	expected := []string{"Meeting", "20231027T100000Z"}
	if !reflect.DeepEqual(res, expected) {
		t.Errorf("StringArray() = %v, want %v", res, expected)
	}
}

func TestICalWithSource_Get(t *testing.T) {
	cb := &ics.ComponentBase{
		Properties: []ics.IANAProperty{
			{BaseProperty: ics.BaseProperty{IANAToken: string(ics.PropertySummary), Value: "Meeting"}},
			{BaseProperty: ics.BaseProperty{IANAToken: string(ics.PropertyDtstart), Value: "20231027T100000Z"}},
		},
	}

	r := &ICalWithSource{
		Header:        map[string]int{"SUMMARY": 0, "DTSTART": 1},
		ComponentBase: cb,
	}

	// sz
	v, err := r.Get("sz")
	if err != nil {
		t.Errorf("Get(sz) error: %v", err)
	}
	if iv, ok := v.(pimtrace.SimpleIntegerValue); !ok || int(iv) != 2 {
		t.Errorf("Get(sz) = %v, want 2", v)
	}

	// property
	v, err = r.Get("SUMMARY.val")
	if err != nil {
		t.Errorf("Get(SUMMARY.val) error: %v", err)
	}
	if sv, ok := v.(pimtrace.SimpleStringValue); !ok || string(sv) != "Meeting" {
		t.Errorf("Get(SUMMARY.val) = %v, want Meeting", v)
	}

	// p.DTSTART
	v, err = r.Get("p.DTSTART")
	if err != nil {
		t.Errorf("Get(p.DTSTART) error: %v", err)
	}
	if sv, ok := v.(pimtrace.SimpleStringValue); !ok || string(sv) != "20231027T100000Z" {
		t.Errorf("Get(p.DTSTART) = %v, want 20231027T100000Z", v)
	}

	// property.DTSTART
	v, err = r.Get("property.DTSTART")
	if err != nil {
		t.Errorf("Get(property.DTSTART) error: %v", err)
	}
	if sv, ok := v.(pimtrace.SimpleStringValue); !ok || string(sv) != "20231027T100000Z" {
		t.Errorf("Get(property.DTSTART) = %v, want 20231027T100000Z", v)
	}

	// p.SUMMARY
	v, err = r.Get("p.SUMMARY")
	if err != nil {
		t.Errorf("Get(p.SUMMARY) error: %v", err)
	}
	if sv, ok := v.(pimtrace.SimpleStringValue); !ok || string(sv) != "Meeting" {
		t.Errorf("Get(p.SUMMARY) = %v, want Meeting", v)
	}

	// malformed p.
	_, err = r.Get("p.")
	if err == nil {
		t.Errorf("Get(p.) expected error for malformed key")
	}

	// bare p
	_, err = r.Get("p")
	if err == nil {
		t.Errorf("Get(p) expected error for too short key")
	}

	// missing property
	_, err = r.Get("NONEXISTENT.val")
	if err == nil {
		t.Errorf("Get(NONEXISTENT.val) expected error")
	}

	// bare SUMMARY should retain previous error (too short / key not found)
	_, err = r.Get("SUMMARY")
	if err == nil {
		t.Errorf("Get(SUMMARY) expected error (bare property unsupported)")
	}
}

func TestData(t *testing.T) {
	var d Data = make([]*ICalWithSource, 0)

	if d.Len() != 0 {
		t.Errorf("Len() = %v, want 0", d.Len())
	}

	r1 := &ICalWithSource{}
	r2 := &ICalWithSource{}

	d = d.SetEntry(0, r1).(Data)
	if d.Len() != 1 {
		t.Errorf("Len() = %v, want 1", d.Len())
	}

	d = d.SetEntry(2, r2).(Data) // Should pad
	if d.Len() != 3 {
		t.Errorf("Len() = %v, want 3", d.Len())
	}
	if d.Entry(2) != r2 {
		t.Errorf("Entry(2) != r2")
	}
	if d.Entry(1) != (*ICalWithSource)(nil) {
		t.Errorf("Entry(1) should be nil padded")
	}
	if d.Entry(5) != nil {
		t.Errorf("Entry(5) should be nil (out of bounds)")
	}

	d = d.Truncate(2).(Data)
	if d.Len() != 2 {
		t.Errorf("Truncate(2) Len = %v, want 2", d.Len())
	}

	if d.Self() == nil {
		t.Errorf("Self() returned nil")
	}

	dNew := d.NewSelf()
	if dNew.Len() != 0 {
		t.Errorf("NewSelf() Len = %v, want 0", dNew.Len())
	}
}

func TestData_Output(t *testing.T) {
	cb := &ics.ComponentBase{
		Properties: []ics.IANAProperty{
			{BaseProperty: ics.BaseProperty{IANAToken: string(ics.PropertySummary), Value: "Meeting"}},
		},
	}
	comp := &ics.VEvent{ComponentBase: *cb}

	var d Data = make([]*ICalWithSource, 0)
	d = append(d, &ICalWithSource{
		Header:        map[string]int{"SUMMARY": 0},
		ComponentBase: cb,
		Component:     comp,
	})

	// Test CSV and Table streams (writing to - stdout)
	//d.WriteCSVFile("-")
	//d.WriteTableFile("-")

	// Test ICal stream
	err := d.WriteICalFile(filepath.Join(t.TempDir(), "test.ics"))
	if err != nil {
		t.Errorf("WriteICalFile error: %v", err)
	}
}

func TestReadICalStream(t *testing.T) {
	icalData := `BEGIN:VCALENDAR
VERSION:2.0
PRODID:-//Example Corp.//Cal//EN
BEGIN:VEVENT
UID:12345
DTSTAMP:20231027T100000Z
SUMMARY:Test Event
END:VEVENT
END:VCALENDAR`

	r := strings.NewReader(icalData)
	sources, err := ReadICalStream(r, "ical", "test.ics")
	if err != nil {
		t.Errorf("ReadICalStream error: %v", err)
	}
	if len(sources) != 1 {
		t.Errorf("ReadICalStream expected 1 event, got %d", len(sources))
	}
	if sources[0].SourceType != "ical" || sources[0].SourceFile != "test.ics" {
		t.Errorf("ReadICalStream source meta incorrect")
	}

	// Test regression fixture: VTIMEZONE + VEVENT to ensure it doesn't panic
	// and timezone is ignored while event is kept, while retaining timestamp interpretation.
	tzData := tzRegressionICS

	rTz := strings.NewReader(tzData)
	tzSources, tzErr := ReadICalStream(rTz, "ical", "tz.ics")
	if tzErr != nil {
		t.Errorf("ReadICalStream (regression) error: %v", tzErr)
	}
	if len(tzSources) != 1 {
		t.Errorf("ReadICalStream (regression) expected exactly 1 event (skipping VTIMEZONE), got %d", len(tzSources))
	} else if ev, ok := tzSources[0].Component.(*ics.VEvent); !ok {
		t.Errorf("ReadICalStream (regression) expected VEVENT, got %T", tzSources[0].Component)
	} else {
		startTime, err := ev.GetStartAt()
		if err != nil {
			t.Errorf("ReadICalStream (regression) GetStartAt error: %v", err)
		} else if startTime.UTC().Format("2006-01-02 15:04:05 -0700 MST") != "2023-10-27 14:00:00 +0000 UTC" {
			t.Errorf("ReadICalStream (regression) GetStartAt expected '2023-10-27 14:00:00 +0000 UTC', got %v", startTime.UTC().Format("2006-01-02 15:04:05 -0700 MST"))
		}
	}

	// Test coverage for another supported component (VTODO)
	todoData := `BEGIN:VCALENDAR
VERSION:2.0
BEGIN:VTODO
UID:67890
SUMMARY:Task
END:VTODO
END:VCALENDAR`

	rTodo := strings.NewReader(todoData)
	todoSources, todoErr := ReadICalStream(rTodo, "ical", "todo.ics")
	if todoErr != nil {
		t.Errorf("ReadICalStream (VTODO) error: %v", todoErr)
	}
	if len(todoSources) != 1 {
		t.Errorf("ReadICalStream (VTODO) expected 1 event, got %d", len(todoSources))
	}

	// Test handling of a valid unknown/extension component type:
	// - default mode safely omits it from query rows without error (recording diagnostics)
	// - StrictGenericComponents(true) returns a controlled error naming the token
	unsupportedData := `BEGIN:VCALENDAR
VERSION:2.0
BEGIN:X-UNKNOWN
UID:99999
END:X-UNKNOWN
END:VCALENDAR`
	unknownSources, unknownErr := ReadICalStream(strings.NewReader(unsupportedData), "ical", "unknown.ics")
	if unknownErr != nil {
		t.Errorf("ReadICalStream (unknown component default) expected nil error, got %v", unknownErr)
	}
	if len(unknownSources) != 0 {
		t.Errorf("ReadICalStream (unknown component default) expected 0 rows, got %d", len(unknownSources))
	}
	_, strictErr := ReadICalStream(strings.NewReader(unsupportedData), "ical", "unknown.ics", pimtrace.StrictGenericComponents(true))
	if strictErr == nil {
		t.Errorf("ReadICalStream (strict generic component) expected error, got nil")
	} else if !strings.Contains(strictErr.Error(), "X-UNKNOWN") {
		t.Errorf("ReadICalStream (strict generic component) expected X-UNKNOWN in error, got %v", strictErr)
	}

	// Test read error / invalid ical? golang-ical is fairly robust, but we can pass invalid data
	badData := `BEGIN:VCALENDAR` // missing END
	rBad := strings.NewReader(badData)
	// golang-ical parses line by line and might just return an empty calendar or error
	_, _ = ReadICalStream(rBad, "ical", "bad.ics") // Just hitting it for coverage
}

func TestICalWithSource_AllDayDatePropertyExtraction(t *testing.T) {
	allDayData := `BEGIN:VCALENDAR
VERSION:2.0
PRODID:-//arran4//golang-ical//EN
BEGIN:VEVENT
UID:event-all-day-test
SUMMARY:All Day Test
DTSTART;VALUE=DATE:20200102
DTEND;VALUE=DATE:20200103
END:VEVENT
END:VCALENDAR`

	sources, err := ReadICalStream(strings.NewReader(allDayData), "ical", "all_day.ics")
	if err != nil {
		t.Fatalf("ReadICalStream error: %v", err)
	}
	if len(sources) != 1 {
		t.Fatalf("expected 1 event, got %d", len(sources))
	}

	val, err := sources[0].Get("p.DTSTART")
	if err != nil {
		t.Fatalf("Get('p.DTSTART') error: %v", err)
	}
	if val.String() != "20200102" {
		t.Errorf("expected '20200102', got %q", val.String())
	}

	valEnd, err := sources[0].Get("p.DTEND")
	if err != nil {
		t.Fatalf("Get('p.DTEND') error: %v", err)
	}
	if valEnd.String() != "20200103" {
		t.Errorf("expected '20200103', got %q", valEnd.String())
	}
}
