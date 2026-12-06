package icaldata

import (
	"pimtrace"
	"strings"
	"testing"
)

const mixedGenericICS = `BEGIN:VCALENDAR
VERSION:2.0
PRODID:-//example//test//EN
BEGIN:VEVENT
UID:evt-1
SUMMARY:Standup Meeting
DTSTART:20260301T090000Z
DTEND:20260301T093000Z
END:VEVENT
BEGIN:X-VENDOR-NOTE
UID:ext-1
SUMMARY:Vendor Extension One
X-TAG:alpha
X-TAG:beta
END:X-VENDOR-NOTE
BEGIN:X-VENDOR-NOTE
UID:ext-2
SUMMARY:Vendor Extension Two
END:X-VENDOR-NOTE
END:VCALENDAR`

const extensionOnlyICS = `BEGIN:VCALENDAR
VERSION:2.0
PRODID:-//example//ext-only//EN
BEGIN:X-CUSTOM-ITEM
UID:only-1
SUMMARY:Extension Only Entry
X-PRIORITY:high
END:X-CUSTOM-ITEM
END:VCALENDAR`

func TestReadICalStream_GenericComponentPolicies(t *testing.T) {
	t.Run("default omits generic rows but keeps standard rows and records diagnostics", func(t *testing.T) {
		diag := &pimtrace.DiagnosticCollector{}
		entries, err := ReadICalStream(strings.NewReader(mixedGenericICS), "ical", "mixed.ics", diag)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(entries) != 1 {
			t.Fatalf("expected 1 standard VEVENT row, got %d", len(entries))
		}
		if got := entries[0].ComponentType(); got != "VEVENT" {
			t.Fatalf("expected VEVENT, got %q", got)
		}
		if val, err := entries[0].Get("component"); err != nil || val.String() != "VEVENT" {
			t.Fatalf("Get(component) = (%v, %v), want VEVENT", val, err)
		}
		if val, err := entries[0].Get("type"); err != nil || val.String() != "VEVENT" {
			t.Fatalf("Get(type) = (%v, %v), want VEVENT", val, err)
		}
		if len(diag.Notices) != 1 || !strings.Contains(diag.Notices[0], "X-VENDOR-NOTE") || !strings.Contains(diag.Notices[0], "count=2") {
			t.Fatalf("unexpected notices: %#v", diag.Notices)
		}
		if len(diag.DiscoveredComponents) != 1 {
			t.Fatalf("expected 1 discovered component entry, got %#v", diag.DiscoveredComponents)
		}
		dc := diag.DiscoveredComponents[0]
		if dc.Source != "mixed.ics" || dc.Token != "X-VENDOR-NOTE" || dc.Count != 2 {
			t.Fatalf("unexpected discovered component: %#v", dc)
		}
	})

	t.Run("include-generic exposes generic rows with component token and repeated properties", func(t *testing.T) {
		diag := &pimtrace.DiagnosticCollector{}
		entries, err := ReadICalStream(strings.NewReader(mixedGenericICS), "ical", "mixed.ics", pimtrace.IncludeGenericComponents(true), diag)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(entries) != 3 {
			t.Fatalf("expected 3 entries (1 VEVENT + 2 X-VENDOR-NOTE), got %d", len(entries))
		}
		if len(diag.Notices) != 0 {
			t.Fatalf("expected no skipped-component notice when -include-generic is active, got %#v", diag.Notices)
		}
		ext := entries[1]
		if ext.ComponentType() != "X-VENDOR-NOTE" {
			t.Fatalf("expected X-VENDOR-NOTE, got %q", ext.ComponentType())
		}
		summary, err := ext.Get("p.SUMMARY")
		if err != nil || summary.String() != "Vendor Extension One" {
			t.Fatalf("Get(p.SUMMARY) = (%v, %v)", summary, err)
		}
		tags, err := ext.Get("p.X-TAG")
		if err != nil {
			t.Fatalf("Get(p.X-TAG) failed: %v", err)
		}
		arr, ok := tags.(pimtrace.SimpleArrayValue)
		if !ok || len(arr) != 2 || arr[0].String() != "alpha" || arr[1].String() != "beta" {
			t.Fatalf("expected repeated X-TAG values preserved as [alpha, beta], got %#v", tags)
		}
		// Ensure extension component SchemaFields exposes component + properties
		var foundComp, foundTag bool
		for _, f := range ext.SchemaFields() {
			if f.QueryExpression == "component" && f.Component == "X-VENDOR-NOTE" {
				foundComp = true
			}
			if f.QueryExpression == "p.X-TAG" && f.Component == "X-VENDOR-NOTE" {
				foundTag = true
			}
		}
		if !foundComp || !foundTag {
			t.Fatalf("SchemaFields missing component or p.X-TAG: %#v", ext.SchemaFields())
		}
	})

	t.Run("extension-only calendar records discovery metadata without error", func(t *testing.T) {
		diag := &pimtrace.DiagnosticCollector{}
		entries, err := ReadICalStream(strings.NewReader(extensionOnlyICS), "ical", "ext.ics", diag)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(entries) != 0 {
			t.Fatalf("expected 0 default rows, got %d", len(entries))
		}
		if len(diag.DiscoveredComponents) != 1 || diag.DiscoveredComponents[0].Token != "X-CUSTOM-ITEM" {
			t.Fatalf("expected discovered X-CUSTOM-ITEM, got %#v", diag.DiscoveredComponents)
		}
	})

	t.Run("strict mode returns controlled error naming component token", func(t *testing.T) {
		_, err := ReadICalStream(strings.NewReader(mixedGenericICS), "ical", "mixed.ics", pimtrace.StrictGenericComponents(true))
		if err == nil || !strings.Contains(err.Error(), "X-VENDOR-NOTE") {
			t.Fatalf("expected controlled error naming X-VENDOR-NOTE, got %v", err)
		}
	})

	t.Run("genuinely malformed ical still fails", func(t *testing.T) {
		malformed := "NOT A VCALENDAR\n"
		_, err := ReadICalStream(strings.NewReader(malformed), "ical", "bad.ics")
		if err == nil {
			t.Fatal("expected malformed ical input to fail, got nil")
		}
	})
}
