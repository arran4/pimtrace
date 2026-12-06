package pimtrace

import (
	"strings"
)

type FieldDescriptor struct {
	Name            string
	QueryExpression string
	Component       string
}

type SchemaDescriber interface {
	SchemaFields() []FieldDescriptor
}

// IncludeGenericComponents opts in to including non-standard/extension components
// (such as iCalendar GeneralComponent / X-* blocks) as queryable rows.
type IncludeGenericComponents bool

// StrictGenericComponents rejects unknown/extension components with a controlled
// error identifying the component token instead of skipping or generically exposing them.
type StrictGenericComponents bool

// SemanticStreamOption marks non-stream-wrapping policy or metadata collector
// options that should be forwarded through ReadFile/ReadTarStream to stream parsers.
type SemanticStreamOption interface {
	SemanticStreamOption()
}

// DiscoveredComponent describes a valid extension/non-default component observed
// during input parsing so schema discovery (-describe) can surface it even when
// excluded from default query rows.
type DiscoveredComponent struct {
	Source     string
	Token      string
	Count      int
	Properties []string
}

// DiagnosticCollector captures non-fatal user-facing notices and non-default
// component discovery metadata for the active invocation's stderr and -describe output.
type DiagnosticCollector struct {
	Notices              []string
	DiscoveredComponents []DiscoveredComponent
}

func (d *DiagnosticCollector) AddNotice(msg string) {
	if d != nil && msg != "" {
		d.Notices = append(d.Notices, msg)
	}
}

func (d *DiagnosticCollector) AddDiscoveredComponent(dc DiscoveredComponent) {
	if d != nil && dc.Token != "" {
		d.DiscoveredComponents = append(d.DiscoveredComponents, dc)
	}
}

// IsQueryable checks if a field name can be safely used in the current basic parser
// without introducing syntax errors or unintended token splitting.
func IsQueryable(s string) bool {
	if s == "" {
		return false
	}
	if strings.ContainsAny(s, " \t\n\r()\"'=<>!&|[]") {
		return false
	}
	return true
}
