package icaldata

import (
	"fmt"
	ics "github.com/arran4/golang-ical"
	"io"
	"pimtrace"
	"pimtrace/dataformats/tabledata"
	"strings"
)

var _ pimtrace.ICalFileOutputCapable = (*Data)(nil)
var _ pimtrace.CSVOutputCapable = (*Data)(nil)
var _ pimtrace.TSVOutputCapable = (*Data)(nil)
var _ pimtrace.TableOutputCapable = (*Data)(nil)
var _ pimtrace.TSVOutputCapable = (*CalendarData)(nil)
var _ pimtrace.ICalFileOutputCapable = (*CalendarData)(nil)
var _ pimtrace.CSVOutputCapable = (*CalendarData)(nil)
var _ pimtrace.TableOutputCapable = (*CalendarData)(nil)

func (icd Data) WriteTSVFile(fName string) error {
	return pimtrace.WriteFileWrapper("TSV", fName, icd.WriteTSVStream)
}

func (icd Data) WriteTSVStream(f io.Writer, fName string) error {
	return tabledata.WriteTsv(icd, f)
}

func (icd Data) WriteCSVFile(fName string) error {
	return pimtrace.WriteFileWrapper("CSV", fName, icd.WriteCSVStream)
}

func (icd Data) WriteCSVStream(f io.Writer, fName string) error {
	return tabledata.WriteCsv(icd, f)
}

func (icd Data) WriteTableFile(fName string) error {
	return pimtrace.WriteFileWrapper("Table", fName, icd.WriteTableStream)
}

func (icd Data) WriteTableStream(f io.Writer, fName string) error {
	return tabledata.WriteTable(icd, f)
}

func (icd Data) WriteICalFile(fName string) error {
	return pimtrace.WriteFileWrapper("ICalFile", fName, icd.WriteICalStream)
}

func (cd *CalendarData) WriteTSVFile(fName string) error {
	return pimtrace.WriteFileWrapper("TSV", fName, cd.WriteTSVStream)
}

func (cd *CalendarData) WriteTSVStream(f io.Writer, _ string) error {
	if cd == nil {
		return tabledata.WriteTsv([]*ICalWithSource(nil), f)
	}
	return tabledata.WriteTsv(cd.Entries, f)
}

func (cd *CalendarData) WriteCSVFile(fName string) error {
	return pimtrace.WriteFileWrapper("CSV", fName, cd.WriteCSVStream)
}

func (cd *CalendarData) WriteCSVStream(f io.Writer, _ string) error {
	if cd == nil {
		return tabledata.WriteCsv([]*ICalWithSource(nil), f)
	}
	return tabledata.WriteCsv(cd.Entries, f)
}

func (cd *CalendarData) WriteTableFile(fName string) error {
	return pimtrace.WriteFileWrapper("Table", fName, cd.WriteTableStream)
}

func (cd *CalendarData) WriteTableStream(f io.Writer, _ string) error {
	if cd == nil {
		return tabledata.WriteTable([]*ICalWithSource(nil), f)
	}
	return tabledata.WriteTable(cd.Entries, f)
}

func (cd *CalendarData) WriteICalFile(fName string) error {
	return pimtrace.WriteFileWrapper("ICalFile", fName, cd.WriteICalStream)
}

func (cd *CalendarData) WriteICalStream(f io.Writer, _ string) error {
	if cd == nil {
		return writeICalStream(nil, nil, f)
	}
	return writeICalStream(cd.Entries, cd.Sources, f)
}

func defaultCalendarProperties() []ics.CalendarProperty {
	return []ics.CalendarProperty{
		{BaseProperty: ics.BaseProperty{IANAToken: "VERSION", Value: "2.0"}},
		{BaseProperty: ics.BaseProperty{IANAToken: "PRODID", Value: "-//arran4//pimtrace//EN"}},
	}
}

func calendarPropMap(props []ics.CalendarProperty) map[string]string {
	m := make(map[string]string, len(props))
	for _, p := range props {
		m[strings.ToUpper(p.IANAToken)] = p.Value
	}
	return m
}

func timezoneID(tz *ics.VTimezone) string {
	if tz == nil {
		return ""
	}
	for _, p := range tz.Properties {
		if strings.EqualFold(p.IANAToken, "TZID") {
			return p.Value
		}
	}
	return ""
}

func checkMetadataCompatibility(base, other *SourceCalendarMetadata) error {
	bm := calendarPropMap(base.CalendarProperties)
	om := calendarPropMap(other.CalendarProperties)
	checked := make(map[string]bool)
	for _, token := range []string{"METHOD", "VERSION", "CALSCALE", "PRODID", "X-WR-CALNAME"} {
		checked[token] = true
		bv, bok := bm[token]
		ov, ook := om[token]
		if bok != ook || bv != ov {
			return fmt.Errorf("conflicting calendar %s metadata between %q (%q) and %q (%q)", token, base.SourceFile, bv, other.SourceFile, ov)
		}
	}
	for token, bv := range bm {
		if checked[token] {
			continue
		}
		if ov, ook := om[token]; ook && bv != ov {
			return fmt.Errorf("conflicting calendar %s metadata between %q (%q) and %q (%q)", token, base.SourceFile, bv, other.SourceFile, ov)
		}
	}
	return nil
}

func (icd Data) WriteICalStream(f io.Writer, _ string) error {
	return writeICalStream(icd, nil, f)
}

func writeICalStream(entries []*ICalWithSource, sources []*SourceCalendarMetadata, f io.Writer) error {
	cal := &ics.Calendar{}

	var metas []*SourceCalendarMetadata
	seenMeta := make(map[*SourceCalendarMetadata]bool)
	for _, meta := range sources {
		if meta != nil && !seenMeta[meta] {
			seenMeta[meta] = true
			metas = append(metas, meta)
		}
	}
	for _, m := range entries {
		if m != nil && m.CalendarMeta != nil && !seenMeta[m.CalendarMeta] {
			seenMeta[m.CalendarMeta] = true
			metas = append(metas, m.CalendarMeta)
		}
	}

	if len(metas) > 0 && len(metas[0].CalendarProperties) > 0 {
		cal.CalendarProperties = append([]ics.CalendarProperty(nil), metas[0].CalendarProperties...)
	} else {
		cal.CalendarProperties = defaultCalendarProperties()
	}

	tzByID := make(map[string]string)
	var timezones []ics.Component
	seenTZPtr := make(map[*ics.VTimezone]bool)
	var passthroughs []ics.Component
	seenPassthrough := make(map[ics.Component]bool)

	for i, meta := range metas {
		if i > 0 {
			if err := checkMetadataCompatibility(metas[0], meta); err != nil {
				return fmt.Errorf("write ical: %w", err)
			}
		}
		for _, tz := range meta.Timezones {
			if tz == nil || seenTZPtr[tz] {
				continue
			}
			id := timezoneID(tz)
			if id != "" {
				serialized := (&ics.Calendar{Components: []ics.Component{tz}}).Serialize()
				if existing, exists := tzByID[id]; exists {
					if existing != serialized {
						return fmt.Errorf("write ical: conflicting VTIMEZONE definition for TZID %q across sources", id)
					}
					// Identical VTIMEZONE definition already registered; emit once.
					seenTZPtr[tz] = true
					continue
				}
				tzByID[id] = serialized
			}
			seenTZPtr[tz] = true
			timezones = append(timezones, tz)
		}
		for _, pt := range meta.PassthroughComponents {
			if pt == nil || seenPassthrough[pt] {
				continue
			}
			seenPassthrough[pt] = true
			passthroughs = append(passthroughs, pt)
		}
	}

	selectedRows := make(map[ics.Component]bool, len(entries))
	for _, m := range entries {
		if m != nil && m.Component != nil {
			selectedRows[m.Component] = true
		}
	}

	cal.Components = append(cal.Components, timezones...)
	for _, m := range entries {
		if m != nil && m.Component != nil {
			cal.Components = append(cal.Components, m.Component)
		}
	}
	for _, pt := range passthroughs {
		if !selectedRows[pt] {
			cal.Components = append(cal.Components, pt)
		}
	}

	if err := cal.SerializeTo(f); err != nil {
		return fmt.Errorf("write ical: %w", err)
	}
	return nil
}
