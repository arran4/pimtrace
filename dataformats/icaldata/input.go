package icaldata

import (
	"fmt"
	"github.com/arran4/golang-ical"
	"io"
	"pimtrace"
	"sort"
	"strings"
)

func ReadICalStream(f io.Reader, fType string, fName string, ops ...any) ([]*ICalWithSource, error) {
	var includeGeneric bool
	var strictGeneric bool
	var diag *pimtrace.DiagnosticCollector
	var metaCollector *SourceMetadataCollector
	for _, op := range ops {
		switch o := op.(type) {
		case pimtrace.IncludeGenericComponents:
			includeGeneric = bool(o)
		case pimtrace.StrictGenericComponents:
			strictGeneric = bool(o)
		case *pimtrace.DiagnosticCollector:
			diag = o
		case *SourceMetadataCollector:
			metaCollector = o
		}
	}

	var result []*ICalWithSource
	cs, err := ics.ParseCalendar(f)
	if err != nil {
		return nil, fmt.Errorf("ical stream: %w", err)
	}

	calMeta := &SourceCalendarMetadata{
		SourceFile:         fName,
		CalendarProperties: append([]ics.CalendarProperty(nil), cs.CalendarProperties...),
	}
	if metaCollector != nil {
		metaCollector.Sources = append(metaCollector.Sources, calMeta)
	}

	type discoveredStat struct {
		count int
		props map[string]bool
	}
	skippedGeneric := make(map[string]*discoveredStat)
	var skippedTokens []string

	for _, ic := range cs.Components {
		var cb *ics.ComponentBase
		switch c := ic.(type) {
		case *ics.VEvent:
			cb = &c.ComponentBase
		case *ics.VTodo:
			cb = &c.ComponentBase
		case *ics.VBusy:
			cb = &c.ComponentBase
		case *ics.VJournal:
			cb = &c.ComponentBase
		case *ics.VTimezone:
			calMeta.Timezones = append(calMeta.Timezones, c)
			continue
		case *ics.VAlarm:
			continue
		case *ics.GeneralComponent:
			token := c.Token
			if token == "" {
				token = "UNKNOWN"
			}
			if strictGeneric {
				return nil, fmt.Errorf("ical stream %s: unsupported generic/extension component %q", fName, token)
			}
			if !includeGeneric {
				calMeta.PassthroughComponents = append(calMeta.PassthroughComponents, c)
				st, ok := skippedGeneric[token]
				if !ok {
					st = &discoveredStat{props: make(map[string]bool)}
					skippedGeneric[token] = st
					skippedTokens = append(skippedTokens, token)
				}
				st.count++
				for _, p := range c.Properties {
					if p.IANAToken != "" {
						st.props[p.IANAToken] = true
					}
				}
				continue
			}
			cb = &c.ComponentBase
		default:
			return nil, fmt.Errorf("ical stream: unsupported component type %T", c)
		}
		header := make(map[string]int, len(cb.Properties))
		for i, p := range cb.Properties {
			header[p.IANAToken] = i
		}
		result = append(result, &ICalWithSource{
			Component:     ic,
			ComponentBase: cb,
			Header:        header,
			SourceFile:    fName,
			SourceType:    fType,
			CalendarMeta:  calMeta,
		})
	}

	if len(skippedTokens) > 0 && diag != nil {
		sort.Strings(skippedTokens)
		var parts []string
		for _, token := range skippedTokens {
			st := skippedGeneric[token]
			props := make([]string, 0, len(st.props))
			for p := range st.props {
				props = append(props, p)
			}
			sort.Strings(props)
			diag.AddDiscoveredComponent(pimtrace.DiscoveredComponent{
				Source:     fName,
				Token:      token,
				Count:      st.count,
				Properties: props,
			})
			parts = append(parts, fmt.Sprintf("%s (count=%d)", token, st.count))
		}
		diag.AddNotice(fmt.Sprintf("source %s: skipped non-default iCalendar component(s) %s; pass -include-generic to query them or -describe to inspect tokens/properties", fName, strings.Join(parts, ", ")))
	}

	return result, nil
}
