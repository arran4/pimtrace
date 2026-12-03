package icaldata

import (
	"fmt"
	"pimtrace"
	"strings"
	"time"

	ics "github.com/arran4/golang-ical"
)

func componentTokenAndBase(ic ics.Component) (string, *ics.ComponentBase, []ics.IANAProperty) {
	if ic == nil {
		return "UNKNOWN", nil, nil
	}
	switch c := ic.(type) {
	case *ics.VEvent:
		return "VEVENT", &c.ComponentBase, c.Properties
	case *ics.VTodo:
		return "VTODO", &c.ComponentBase, c.Properties
	case *ics.VJournal:
		return "VJOURNAL", &c.ComponentBase, c.Properties
	case *ics.VBusy:
		return "VBUSY", &c.ComponentBase, c.Properties
	case *ics.VTimezone:
		return "VTIMEZONE", &c.ComponentBase, c.Properties
	case *ics.VAlarm:
		return "VALARM", &c.ComponentBase, c.Properties
	case *ics.Standard:
		return "STANDARD", &c.ComponentBase, c.Properties
	case *ics.Daylight:
		return "DAYLIGHT", &c.ComponentBase, c.Properties
	case *ics.GeneralComponent:
		tok := c.Token
		if tok == "" {
			tok = "UNKNOWN"
		}
		return tok, &c.ComponentBase, c.Properties
	default:
		return fmt.Sprintf("%T", ic), nil, ic.UnknownPropertiesIANAProperties()
	}
}

func matchingPropertyIndices(props []ics.IANAProperty, prop string) []int {
	var idxs []int
	for i, p := range props {
		if p.IANAToken == prop {
			idxs = append(idxs, i)
		}
	}
	return idxs
}

// ICalTriggerValue represents an iCalendar TRIGGER property, preserving both raw text
// and whether it is a relative duration or absolute DATE-TIME trigger.
type ICalTriggerValue struct {
	OriginalString string
	TriggerType    string // "relative" or "absolute"
	ParsedTime     *time.Time
}

var (
	_ pimtrace.Value = (*ICalTriggerValue)(nil)
	_ pimtrace.Entry = (*ICalTriggerValue)(nil)
)

func newICalTriggerValue(prop ics.IANAProperty) *ICalTriggerValue {
	trigType := "relative"
	var parsed *time.Time

	isDateTimeParam := false
	for _, val := range prop.ICalParameters["VALUE"] {
		if strings.EqualFold(val, "DATE-TIME") {
			isDateTimeParam = true
			break
		}
	}
	raw := prop.Value
	if isDateTimeParam || (!strings.HasPrefix(raw, "-") && !strings.HasPrefix(raw, "+") && !strings.HasPrefix(raw, "P") && strings.HasSuffix(raw, "Z") && len(raw) >= 16) {
		for _, layout := range []string{"20060102T150405Z", "20060102T150405"} {
			if t, err := time.Parse(layout, raw); err == nil {
				trigType = "absolute"
				tt := t
				parsed = &tt
				break
			}
		}
		if isDateTimeParam {
			trigType = "absolute"
		}
	}

	return &ICalTriggerValue{
		OriginalString: raw,
		TriggerType:    trigType,
		ParsedTime:     parsed,
	}
}

func (v *ICalTriggerValue) Get(key string) (pimtrace.Value, error) {
	switch key {
	case "type", "kind":
		return pimtrace.SimpleStringValue(v.TriggerType), nil
	case "value":
		return pimtrace.SimpleStringValue(v.OriginalString), nil
	default:
		return nil, fmt.Errorf("iCal trigger get %w, %s", ErrKeyNotFound, key)
	}
}

func (v *ICalTriggerValue) Type() pimtrace.Type { return pimtrace.String }
func (v *ICalTriggerValue) String() string      { return v.OriginalString }
func (v *ICalTriggerValue) Array() []pimtrace.Value {
	return []pimtrace.Value{v}
}
func (v *ICalTriggerValue) Time() *time.Time { return v.ParsedTime }
func (v *ICalTriggerValue) Integer() *int {
	return pimtrace.SimpleStringValue(v.OriginalString).Integer()
}
func (v *ICalTriggerValue) Float64() *float64 {
	return pimtrace.SimpleStringValue(v.OriginalString).Float64()
}
func (v *ICalTriggerValue) Equal(jv pimtrace.Value) bool {
	if v.ParsedTime != nil {
		if vt := jv.Time(); vt != nil {
			return v.ParsedTime.Equal(*vt)
		}
	}
	return v.String() == jv.String()
}
func (v *ICalTriggerValue) Less(jv pimtrace.Value) bool {
	if v.ParsedTime != nil {
		if vt := jv.Time(); vt != nil {
			return v.ParsedTime.Before(*vt)
		}
	}
	return v.String() < jv.String()
}
func (v *ICalTriggerValue) Elements() int { return 1 }
func (v *ICalTriggerValue) Length() int   { return len(v.OriginalString) }
func (v *ICalTriggerValue) Truthy() bool  { return v.OriginalString != "" }

// SubComponentEntry represents any nested iCalendar subcomponent (such as VALARM or X-*)
// attached to an owning record while preserving parent identity.
type SubComponentEntry struct {
	Component     ics.Component
	ComponentBase *ics.ComponentBase
	Properties    []ics.IANAProperty
	Token         string
	Parent        *ICalWithSource
	Index         int
}

var (
	_ pimtrace.Entry           = (*SubComponentEntry)(nil)
	_ pimtrace.Value           = (*SubComponentEntry)(nil)
	_ pimtrace.HasStringArray  = (*SubComponentEntry)(nil)
	_ pimtrace.SchemaDescriber = (*SubComponentEntry)(nil)
)

func newSubComponentEntry(ic ics.Component, parent *ICalWithSource, idx int) *SubComponentEntry {
	tok, cb, props := componentTokenAndBase(ic)
	return &SubComponentEntry{
		Component:     ic,
		ComponentBase: cb,
		Properties:    props,
		Token:         tok,
		Parent:        parent,
		Index:         idx,
	}
}

func (e *SubComponentEntry) ComponentType() string {
	return e.Token
}

func (e *SubComponentEntry) SubComponents() []*SubComponentEntry {
	if e == nil || e.Component == nil {
		return nil
	}
	subs := e.Component.SubComponents()
	out := make([]*SubComponentEntry, 0, len(subs))
	for i, sc := range subs {
		if sc == nil {
			continue
		}
		out = append(out, newSubComponentEntry(sc, e.Parent, i))
	}
	return out
}

func (e *SubComponentEntry) Get(key string) (pimtrace.Value, error) {
	ks := strings.SplitN(key, ".", 2)
	switch ks[0] {
	case "component", "type":
		if len(ks) > 1 && ks[1] != "" {
			return nil, fmt.Errorf("iCal subcomponent get %w, %s", ErrKeyNotFound, key)
		}
		return pimtrace.SimpleStringValue(e.Token), nil
	case "index":
		if len(ks) > 1 && ks[1] != "" {
			return nil, fmt.Errorf("iCal subcomponent get %w, %s", ErrKeyNotFound, key)
		}
		return pimtrace.SimpleIntegerValue(e.Index), nil
	case "sz", "sized":
		return pimtrace.SimpleIntegerValue(len(e.Properties)), nil
	case "parent":
		if len(ks) < 2 || ks[1] == "" {
			if e.Parent == nil {
				return &pimtrace.SimpleNilValue{}, nil
			}
			return nil, fmt.Errorf("iCal subcomponent get %w, %s", ErrHeaderError, key)
		}
		if e.Parent == nil {
			return nil, fmt.Errorf("iCal subcomponent get %w, %s", ErrKeyNotFound, key)
		}
		return e.Parent.Get(ks[1])
	case "sub", "subcomponents":
		coll := &SubComponentCollection{Parent: e.Parent, Entries: e.SubComponents()}
		if len(ks) == 1 {
			return coll, nil
		}
		if strings.Contains(ks[1], "[") {
			return nil, fmt.Errorf("iCal subcomponent get %w, %s", ErrKeyNotFound, key)
		}
		return coll.Get(ks[1])
	case "p", "property":
		if len(ks) < 2 || ks[1] == "" {
			return nil, fmt.Errorf("iCal subcomponent get %w, %s", ErrHeaderError, key)
		}
		return e.getProperty(ks[1])
	default:
		return nil, fmt.Errorf("iCal subcomponent get %w, %s", ErrKeyNotFound, key)
	}
}

func (e *SubComponentEntry) getProperty(propKey string) (pimtrace.Value, error) {
	if strings.HasSuffix(propKey, ".type") {
		baseProp := strings.TrimSuffix(propKey, ".type")
		if baseProp == "TRIGGER" {
			idxs := matchingPropertyIndices(e.Properties, "TRIGGER")
			if len(idxs) == 0 {
				return nil, fmt.Errorf("iCal subcomponent get %w, %s", ErrHeaderError, propKey)
			}
			tv := newICalTriggerValue(e.Properties[idxs[0]])
			return pimtrace.SimpleStringValue(tv.TriggerType), nil
		}
	}
	idxs := matchingPropertyIndices(e.Properties, propKey)
	if len(idxs) == 0 {
		return nil, fmt.Errorf("iCal subcomponent get %w, %s", ErrHeaderError, propKey)
	}
	propToValue := func(idx int) pimtrace.Value {
		if propKey == "TRIGGER" {
			return newICalTriggerValue(e.Properties[idx])
		}
		return pimtrace.SimpleStringValue(e.Properties[idx].Value)
	}
	if len(idxs) == 1 {
		return propToValue(idxs[0]), nil
	}
	vals := make([]pimtrace.Value, 0, len(idxs))
	for _, idx := range idxs {
		vals = append(vals, propToValue(idx))
	}
	return pimtrace.SimpleArrayValue(vals), nil
}

func (e *SubComponentEntry) HeadersStringArray() []string {
	seen := make(map[string]bool)
	var headers []string
	headers = append(headers, "component")
	for _, p := range e.Properties {
		if !seen[p.IANAToken] {
			seen[p.IANAToken] = true
			headers = append(headers, p.IANAToken)
		}
	}
	return headers
}

func (e *SubComponentEntry) StringArray(header []string) []string {
	out := make([]string, 0, len(header))
	for _, h := range header {
		if h == "component" || h == "type" {
			out = append(out, e.Token)
			continue
		}
		idxs := matchingPropertyIndices(e.Properties, h)
		if len(idxs) == 0 {
			out = append(out, "")
			continue
		}
		vals := make([]string, 0, len(idxs))
		for _, idx := range idxs {
			vals = append(vals, e.Properties[idx].Value)
		}
		out = append(out, strings.Join(vals, ", "))
	}
	return out
}

func (e *SubComponentEntry) SchemaFields() []pimtrace.FieldDescriptor {
	var fields []pimtrace.FieldDescriptor
	fields = append(fields, pimtrace.FieldDescriptor{
		Name:            "component",
		QueryExpression: "child.component",
		Component:       e.Token,
	})
	seen := make(map[string]bool)
	for _, p := range e.Properties {
		if seen[p.IANAToken] {
			continue
		}
		seen[p.IANAToken] = true
		fields = append(fields, pimtrace.FieldDescriptor{
			Name:            p.IANAToken,
			QueryExpression: "child.p." + p.IANAToken,
			Component:       e.Token,
		})
	}
	return fields
}

func (e *SubComponentEntry) Type() pimtrace.Type { return pimtrace.String }
func (e *SubComponentEntry) String() string {
	var summaryParts []string
	for _, key := range []string{"ACTION", "TRIGGER", "SUMMARY", "DESCRIPTION"} {
		for _, p := range e.Properties {
			if p.IANAToken == key {
				summaryParts = append(summaryParts, key+"="+p.Value)
				break
			}
		}
	}
	if len(summaryParts) == 0 {
		return e.Token
	}
	return fmt.Sprintf("%s(%s)", e.Token, strings.Join(summaryParts, ", "))
}
func (e *SubComponentEntry) Array() []pimtrace.Value     { return []pimtrace.Value{e} }
func (e *SubComponentEntry) Time() *time.Time            { return nil }
func (e *SubComponentEntry) Integer() *int               { return nil }
func (e *SubComponentEntry) Float64() *float64           { return nil }
func (e *SubComponentEntry) Equal(jv pimtrace.Value) bool { return e.String() == jv.String() }
func (e *SubComponentEntry) Less(jv pimtrace.Value) bool { return e.String() < jv.String() }
func (e *SubComponentEntry) Elements() int               { return 1 }
func (e *SubComponentEntry) Length() int                 { return len(e.String()) }
func (e *SubComponentEntry) Truthy() bool                { return true }

// SubComponentCollection exposes an ordered collection of SubComponentEntry items
// as both an array-typed pimtrace.Value and a navigable pimtrace.Entry.
type SubComponentCollection struct {
	Parent      *ICalWithSource
	FilterToken string
	Entries     []*SubComponentEntry
}

var (
	_ pimtrace.Value = (*SubComponentCollection)(nil)
	_ pimtrace.Entry = (*SubComponentCollection)(nil)
)

func (c *SubComponentCollection) filterByToken(token string) *SubComponentCollection {
	var filtered []*SubComponentEntry
	for _, e := range c.Entries {
		if strings.EqualFold(e.Token, token) {
			filtered = append(filtered, e)
		}
	}
	return &SubComponentCollection{
		Parent:      c.Parent,
		FilterToken: token,
		Entries:     filtered,
	}
}

func (c *SubComponentCollection) Get(key string) (pimtrace.Value, error) {
	if key == "" {
		return c, nil
	}
	if strings.Contains(key, "[") {
		return nil, fmt.Errorf("iCal subcomponents get %w, %s", ErrKeyNotFound, key)
	}
	ks := strings.SplitN(key, ".", 2)
	switch ks[0] {
	case "count", "sz", "sized":
		if len(ks) > 1 && ks[1] != "" {
			return nil, fmt.Errorf("iCal subcomponents get %w, %s", ErrKeyNotFound, key)
		}
		return pimtrace.SimpleIntegerValue(len(c.Entries)), nil
	default:
		filtered := c.filterByToken(ks[0])
		if len(ks) == 1 {
			return filtered, nil
		}
		return filtered.Get(ks[1])
	}
}

func (c *SubComponentCollection) Type() pimtrace.Type { return pimtrace.Array }
func (c *SubComponentCollection) Array() []pimtrace.Value {
	vals := make([]pimtrace.Value, len(c.Entries))
	for i, e := range c.Entries {
		vals[i] = e
	}
	return vals
}
func (c *SubComponentCollection) String() string {
	parts := make([]string, len(c.Entries))
	for i, e := range c.Entries {
		parts[i] = e.String()
	}
	return "[" + strings.Join(parts, "; ") + "]"
}
func (c *SubComponentCollection) Time() *time.Time   { return nil }
func (c *SubComponentCollection) Integer() *int      { return nil }
func (c *SubComponentCollection) Float64() *float64  { return nil }
func (c *SubComponentCollection) Equal(jv pimtrace.Value) bool {
	return c.String() == jv.String()
}
func (c *SubComponentCollection) Less(jv pimtrace.Value) bool {
	return c.String() < jv.String()
}
func (c *SubComponentCollection) Elements() int { return len(c.Entries) }
func (c *SubComponentCollection) Length() int   { return len(c.Entries) }
func (c *SubComponentCollection) Truthy() bool  { return len(c.Entries) > 0 }
