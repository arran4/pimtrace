package icaldata

import (
	"errors"
	"fmt"
	"github.com/arran4/golang-ical"
	"pimtrace"
	"strings"
)

var (
	ErrKeyNotFound = errors.New("key not found")
	ErrHeaderError = errors.New("header error")
)

// SourceCalendarMetadata retains calendar-level properties, timezone definitions,
// and non-row passthrough components from the parsed source calendar so native
// iCalendar output preserves metadata and extensions without inventing fields.
type SourceCalendarMetadata struct {
	SourceFile            string
	CalendarProperties    []ics.CalendarProperty
	Timezones             []*ics.VTimezone
	PassthroughComponents []ics.Component
}

type ICalWithSource struct {
	Component     ics.Component
	ComponentBase *ics.ComponentBase
	SourceType    string
	SourceFile    string
	Header        map[string]int
	CalendarMeta  *SourceCalendarMetadata
}

var _ pimtrace.Entry = (*ICalWithSource)(nil)
var _ pimtrace.HasStringArray = (*ICalWithSource)(nil)

func (s *ICalWithSource) Self() *ICalWithSource {
	return s
}

// ComponentType returns the iCalendar component token for this entry
// (e.g., VEVENT, VTODO, or an extension token such as X-CUSTOM).
func (s *ICalWithSource) ComponentType() string {
	tok, _, _ := componentTokenAndBase(s.Component)
	return tok
}

// SubComponents returns all immediate nested subcomponents in original calendar order.
func (s *ICalWithSource) SubComponents() []*SubComponentEntry {
	if s == nil || s.Component == nil {
		return nil
	}
	subs := s.Component.SubComponents()
	out := make([]*SubComponentEntry, 0, len(subs))
	for i, sc := range subs {
		if sc == nil {
			continue
		}
		out = append(out, newSubComponentEntry(sc, s, i))
	}
	return out
}

func (s *ICalWithSource) SchemaFields() []pimtrace.FieldDescriptor {
	var fields []pimtrace.FieldDescriptor
	seen := make(map[string]bool)

	compType := s.ComponentType()
	fields = append(fields, pimtrace.FieldDescriptor{
		Name:            "component",
		QueryExpression: "component",
		Component:       compType,
	})

	if s.ComponentBase != nil {
		for _, prop := range s.ComponentBase.Properties {
			if !seen[prop.IANAToken] {
				seen[prop.IANAToken] = true
				fields = append(fields, pimtrace.FieldDescriptor{
					Name:            prop.IANAToken,
					QueryExpression: "p." + prop.IANAToken,
					Component:       compType,
				})
			}
		}
	}

	subs := s.SubComponents()
	if len(subs) > 0 {
		fields = append(fields, pimtrace.FieldDescriptor{
			Name:            "subcomponents",
			QueryExpression: "sub",
			Component:       compType,
		})
		seenSubTok := make(map[string]bool)
		seenSubProp := make(map[string]bool)
		for _, sub := range subs {
			if !seenSubTok[sub.Token] {
				seenSubTok[sub.Token] = true
				fields = append(fields,
					pimtrace.FieldDescriptor{
						Name:            sub.Token,
						QueryExpression: "sub." + sub.Token,
						Component:       compType,
					},
					pimtrace.FieldDescriptor{
						Name:            sub.Token + ".count",
						QueryExpression: "sub." + sub.Token + ".count",
						Component:       compType,
					},
				)
			}
			for _, prop := range sub.Properties {
				pk := sub.Token + "|" + prop.IANAToken
				if seenSubProp[pk] {
					continue
				}
				seenSubProp[pk] = true
				fields = append(fields, pimtrace.FieldDescriptor{
					Name:            prop.IANAToken,
					QueryExpression: "sub." + sub.Token + "[0].p." + prop.IANAToken,
					Component:       compType + "/" + sub.Token,
				})
				if prop.IANAToken == "TRIGGER" {
					fields = append(fields, pimtrace.FieldDescriptor{
						Name:            "TRIGGER.type",
						QueryExpression: "sub." + sub.Token + "[0].p.TRIGGER.type",
						Component:       compType + "/" + sub.Token,
					})
				}
			}
		}
	}
	return fields
}

var _ pimtrace.SchemaDescriber = (*ICalWithSource)(nil)

func (s *ICalWithSource) HeadersStringArray() (result []string) {
	result = make([]string, 0, len(s.Header))
	for h := range s.Header {
		result = append(result, h)
	}
	return
}

func (s *ICalWithSource) propertyIndices(prop string) []int {
	var idxs []int
	if s.ComponentBase != nil {
		for i, p := range s.ComponentBase.Properties {
			if p.IANAToken == prop {
				idxs = append(idxs, i)
			}
		}
	}
	if len(idxs) == 0 && s.Header != nil {
		if i, ok := s.Header[prop]; ok && s.ComponentBase != nil && i >= 0 && i < len(s.ComponentBase.Properties) {
			idxs = append(idxs, i)
		}
	}
	return idxs
}

func (s *ICalWithSource) StringArray(header []string) (result []string) {
	for _, h := range header {
		idxs := s.propertyIndices(h)
		if len(idxs) == 0 {
			continue
		}
		if len(idxs) == 1 {
			result = append(result, s.ComponentBase.Properties[idxs[0]].Value)
			continue
		}
		vals := make([]string, 0, len(idxs))
		for _, idx := range idxs {
			vals = append(vals, s.ComponentBase.Properties[idx].Value)
		}
		result = append(result, strings.Join(vals, ", "))
	}
	return
}

func (s *ICalWithSource) getPropertyValue(prop string, index int) (pimtrace.Value, error) {
	// If it's a date/time property, try to use parsed time semantics from golang-ical to preserve TZID
	origValue := s.ComponentBase.Properties[index].Value
	if prop == "DTSTART" || prop == "DTEND" || prop == "DUE" || prop == "EXDATE" || prop == "RDATE" || prop == "RECURRENCE-ID" || prop == "DTSTAMP" || prop == "CREATED" || prop == "LAST-MODIFIED" {
		if ve, ok := s.Component.(*ics.VEvent); ok {
			var err error
			switch prop {
			case "DTSTART":
				dt, err2 := ve.GetStartAt()
				if err2 == nil {
					return ICalTimeValue{T: dt, OriginalString: origValue}, nil
				}
				return nil, err2
			case "DTEND":
				dt, err2 := ve.GetEndAt()
				if err2 == nil {
					return ICalTimeValue{T: dt, OriginalString: origValue}, nil
				}
				return nil, err2
			default:
			}
			_ = err
		} else if vt, ok := s.Component.(*ics.VTodo); ok {
			var err error
			switch prop {
			case "DTSTART":
				dt, err2 := vt.GetStartAt()
				if err2 == nil {
					return ICalTimeValue{T: dt, OriginalString: origValue}, nil
				}
				return nil, err2
			case "DUE":
				dt, err2 := vt.GetDueAt()
				if err2 == nil {
					return ICalTimeValue{T: dt, OriginalString: origValue}, nil
				}
				return nil, err2
			default:
			}
			_ = err
		}
	}

	// Default to returning the raw string value
	return pimtrace.SimpleStringValue(origValue), nil
}

func (s *ICalWithSource) getPropertyValues(prop string) (pimtrace.Value, error) {
	idxs := s.propertyIndices(prop)
	if len(idxs) == 0 {
		return nil, fmt.Errorf("iCal get %w, %s", ErrHeaderError, prop)
	}
	if len(idxs) == 1 {
		return s.getPropertyValue(prop, idxs[0])
	}
	vals := make([]pimtrace.Value, 0, len(idxs))
	for _, idx := range idxs {
		v, err := s.getPropertyValue(prop, idx)
		if err != nil {
			return nil, err
		}
		vals = append(vals, v)
	}
	return pimtrace.SimpleArrayValue(vals), nil
}

func (s *ICalWithSource) Get(key string) (pimtrace.Value, error) {
	ks := strings.SplitN(key, ".", 2)
	switch ks[0] {
	case "component", "type":
		if len(ks) > 1 && ks[1] != "" {
			return nil, fmt.Errorf("iCal get %w, %s", ErrKeyNotFound, key)
		}
		return pimtrace.SimpleStringValue(s.ComponentType()), nil
	case "sub", "subcomponents":
		coll := &SubComponentCollection{Parent: s, Entries: s.SubComponents()}
		if len(ks) == 1 {
			return coll, nil
		}
		if strings.Contains(ks[1], "[") {
			return nil, fmt.Errorf("iCal get %w, %s", ErrKeyNotFound, key)
		}
		return coll.Get(ks[1])
	case "sz", "sized":
		if s.ComponentBase == nil {
			return pimtrace.SimpleIntegerValue(0), nil
		}
		return pimtrace.SimpleIntegerValue(len(s.ComponentBase.Properties)), nil
	case "p", "property":
		if len(ks) < 2 || ks[1] == "" {
			return nil, fmt.Errorf("iCal get %w, %s", ErrHeaderError, key)
		}
		return s.getPropertyValues(ks[1])
	default:
		if len(ks) > 1 {
			return s.getPropertyValues(ks[0])
		}
		return nil, fmt.Errorf("iCal get %w, %s", ErrKeyNotFound, key)
	}
}

type Data []*ICalWithSource

func (icd Data) Truncate(n int) pimtrace.Data {
	icd = (([]*ICalWithSource)(icd))[:n]
	return icd
}

func (icd Data) SetEntry(n int, entry pimtrace.Entry) pimtrace.Data {
	for n > len(icd) {
		icd = append((([]*ICalWithSource)(icd)), nil)
	}
	if n == len(icd) {
		icd = append(icd, entry.(*ICalWithSource))
	} else {
		(([]*ICalWithSource)(icd))[n] = entry.(*ICalWithSource)
	}
	return icd

}

func (icd Data) Len() int {
	return len([]*ICalWithSource(icd))
}

func (icd Data) Entry(n int) pimtrace.Entry {
	if n >= len([]*ICalWithSource(icd)) || n < 0 {
		return nil
	}
	return ([]*ICalWithSource(icd))[n]
}

func (icd Data) Self() []*ICalWithSource {
	return []*ICalWithSource(icd)
}

func (icd Data) NewSelf() pimtrace.Data {
	return Data(make([]*ICalWithSource, 0))
}

var _ pimtrace.Data = Data(nil)

// SourceMetadataCollector captures parsed SourceCalendarMetadata even when a
// calendar yields zero queryable row entries (e.g., VTIMEZONE-only or extension-only).
type SourceMetadataCollector struct {
	Sources []*SourceCalendarMetadata
}

func (*SourceMetadataCollector) SemanticStreamOption() {}

// CalendarData preserves parsed calendar-level metadata, timezones, and passthrough
// components independently of surviving query rows (including zero-row results).
type CalendarData struct {
	Entries []*ICalWithSource
	Sources []*SourceCalendarMetadata
}

func (cd *CalendarData) Truncate(n int) pimtrace.Data {
	if n < 0 {
		n = 0
	}
	if n > len(cd.Entries) {
		n = len(cd.Entries)
	}
	cd.Entries = cd.Entries[:n]
	return cd
}

func (cd *CalendarData) SetEntry(n int, entry pimtrace.Entry) pimtrace.Data {
	for n > len(cd.Entries) {
		cd.Entries = append(cd.Entries, nil)
	}
	iw, _ := entry.(*ICalWithSource)
	if n == len(cd.Entries) {
		cd.Entries = append(cd.Entries, iw)
	} else {
		cd.Entries[n] = iw
	}
	return cd
}

func (cd *CalendarData) Len() int {
	return len(cd.Entries)
}

func (cd *CalendarData) Entry(n int) pimtrace.Entry {
	if n >= len(cd.Entries) || n < 0 {
		return nil
	}
	return cd.Entries[n]
}

func (cd *CalendarData) Self() []*ICalWithSource {
	return cd.Entries
}

func (cd *CalendarData) NewSelf() pimtrace.Data {
	sourcesCopy := make([]*SourceCalendarMetadata, len(cd.Sources))
	copy(sourcesCopy, cd.Sources)
	return &CalendarData{
		Entries: make([]*ICalWithSource, 0),
		Sources: sourcesCopy,
	}
}

var _ pimtrace.Data = (*CalendarData)(nil)
