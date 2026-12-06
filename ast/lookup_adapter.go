package ast

import (
	"errors"
	"fmt"
	"pimtrace"
	"reflect"
	"strconv"
	"strings"

	"github.com/arran4/lookup"
)

// isMissingFieldError reports whether err represents an absent field/property/header
// rather than a syntax, type, nil-entry, or parse failure.
func isMissingFieldError(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "key not found") || strings.Contains(msg, "header error")
}

func isNilEntryValue(e pimtrace.Entry) bool {
	if e == nil {
		return true
	}
	v := reflect.ValueOf(e)
	switch v.Kind() {
	case reflect.Pointer, reflect.Interface, reflect.Slice, reflect.Map, reflect.Func, reflect.Chan:
		return v.IsNil()
	}
	return false
}

// EntryPathor adapts a pimtrace.Entry to lookup.Pathor / lookup.Finder.
type EntryPathor struct {
	lookup.Pathor
	Entry pimtrace.Entry
}

var _ lookup.Finder = (*EntryPathor)(nil)
var _ lookup.Pathor = (*EntryPathor)(nil)

func NewEntryPathor(e pimtrace.Entry) *EntryPathor {
	return &EntryPathor{
		Pathor: lookup.Reflect(e),
		Entry:  e,
	}
}

func (e *EntryPathor) Find(path string, opts ...lookup.Runner) lookup.Pathor {
	if isNilEntryValue(e.Entry) {
		return lookup.NewInvalidor(path, fmt.Errorf("nil entry (%T)", e.Entry))
	}
	if path == "" {
		if len(opts) > 0 {
			return runOptsOnPathor(e, opts)
		}
		return e
	}

	val, err := e.Entry.Get(path)
	if err == nil {
		return wrapValueAsPathor(val, opts...)
	}

	if isEntryNamespacePrefix(path) && isMissingFieldError(err) {
		return &prefixPathor{
			Pathor: lookup.NewInvalidor(path, err),
			entry:  e.Entry,
			prefix: path,
		}
	}

	return lookup.NewInvalidor(path, err)
}

func isEntryNamespacePrefix(s string) bool {
	switch s {
	case "c", "column", "h", "header", "p", "property", "sub", "subcomponents", "parent", "child":
		return true
	}
	return false
}

// prefixPathor resolves a namespace prefix (such as "c", "p", "h") followed by
// a quoted/escaped key or nested segment (e.g., c."user.email" or p.ATTENDEE[0]).
type prefixPathor struct {
	lookup.Pathor
	entry  pimtrace.Entry
	prefix string
}

func (p *prefixPathor) Find(path string, opts ...lookup.Runner) lookup.Pathor {
	if path == "" {
		if len(opts) > 0 {
			return runOptsOnPathor(p, opts)
		}
		return p
	}
	full := p.prefix + "." + path
	val, err := p.entry.Get(full)
	if err == nil {
		return wrapValueAsPathor(val, opts...)
	}
	if isEntryNamespacePrefix(path) && isMissingFieldError(err) {
		return &prefixPathor{
			Pathor: lookup.NewInvalidor(full, err),
			entry:  p.entry,
			prefix: full,
		}
	}
	return lookup.NewInvalidor(full, err)
}

// arrayPathor adapts ordered pimtrace.Value slices (such as SimpleArrayValue or repeated
// iCalendar properties) to lookup.Pathor so lookup.Index (including negative indices) works uniformly.
type arrayPathor struct {
	lookup.Pathor
	val   pimtrace.Value
	items []pimtrace.Value
}

func newArrayPathor(val pimtrace.Value, items []pimtrace.Value) *arrayPathor {
	return &arrayPathor{
		Pathor: lookup.Reflect(items),
		val:    val,
		items:  items,
	}
}

func (a *arrayPathor) Raw() interface{} {
	return a.val
}

func (a *arrayPathor) Find(path string, opts ...lookup.Runner) lookup.Pathor {
	if path == "" && len(opts) == 0 {
		return a
	}
	if path != "" {
		if idx, err := strconv.Atoi(path); err == nil {
			return a.atIndex(idx, path, opts...)
		}
		if entry, ok := a.val.(pimtrace.Entry); ok {
			val, err := entry.Get(path)
			if err == nil {
				return wrapValueAsPathor(val, opts...)
			}
			if isEntryNamespacePrefix(path) && isMissingFieldError(err) {
				return &prefixPathor{
					Pathor: lookup.NewInvalidor(path, err),
					entry:  entry,
					prefix: path,
				}
			}
			return lookup.NewInvalidor(path, err)
		}
		return lookup.NewInvalidor(path, fmt.Errorf("invalid collection index %q", path))
	}
	// Apply lookup.Runner options (e.g. lookup.Index("0") from CompileSimplePath "[0]")
	return runOptsOnPathor(a, opts)
}

func (a *arrayPathor) atIndex(idx int, label string, opts ...lookup.Runner) lookup.Pathor {
	orig := idx
	if idx < 0 {
		idx = len(a.items) + idx
	}
	if idx < 0 || idx >= len(a.items) {
		return lookup.NewInvalidor(label, fmt.Errorf("index %d out of range for collection of length %d", orig, len(a.items)))
	}
	return wrapValueAsPathor(a.items[idx], opts...)
}

func wrapValueAsPathor(val pimtrace.Value, opts ...lookup.Runner) lookup.Pathor {
	if val == nil {
		return lookup.Reflect(&pimtrace.SimpleNilValue{})
	}
	var base lookup.Pathor
	if arr, ok := val.(pimtrace.SimpleArrayValue); ok {
		base = newArrayPathor(arr, arr.Array())
	} else if val.Type() == pimtrace.Array {
		base = newArrayPathor(val, val.Array())
	} else if entry, ok := val.(pimtrace.Entry); ok {
		if isNilEntryValue(entry) {
			return lookup.NewInvalidor("", fmt.Errorf("nil entry (%T)", val))
		}
		base = NewEntryPathor(entry)
	} else {
		base = lookup.Reflect(val)
	}
	if len(opts) > 0 {
		return runOptsOnPathor(base, opts)
	}
	return base
}

func runOptsOnPathor(base lookup.Pathor, opts []lookup.Runner) lookup.Pathor {
	cur := base
	for _, opt := range opts {
		if opt == nil {
			continue
		}
		target := cur
		if ap, ok := cur.(*arrayPathor); ok {
			target = lookup.Reflect(ap.items)
		}
		next := opt.Run(lookup.NewScope(cur, target))
		if next == nil {
			return lookup.NewInvalidor("", fmt.Errorf("option evaluation returned nil"))
		}
		if _, isInv := next.(*lookup.Invalidor); isInv {
			return next
		}
		if pv, ok := next.Raw().(pimtrace.Value); ok {
			cur = wrapValueAsPathor(pv)
		} else {
			cur = next
		}
	}
	return cur
}

// ResolveEntryPath is the single unified navigation boundary for filters, projections,
// sorting, grouping, aggregation, and schema discovery.
func ResolveEntryPath(e pimtrace.Entry, path string) (pimtrace.Value, error) {
	if isNilEntryValue(e) {
		return nil, fmt.Errorf("entry lookup %q: nil entry (%T)", path, e)
	}

	// Fast literal path preserves existing literal keys (such as CSV columns containing dots)
	// and avoids splitting keys that Entry.Get resolves directly.
	val, literalErr := e.Get(path)
	if literalErr == nil {
		if val == nil {
			return &pimtrace.SimpleNilValue{}, nil
		}
		return val, nil
	}
	if !isMissingFieldError(literalErr) {
		return nil, literalErr
	}

	// Structured path resolution via lookup.CompileSimplePath (supports quoted/escaped fields,
	// nested entries, and positive/negative collection indexing).
	rel, compileErr := lookup.CompileSimplePath(path)
	if compileErr != nil {
		return nil, fmt.Errorf("invalid path %q: %w", path, compileErr)
	}

	root := NewEntryPathor(e)
	res := rel.Run(lookup.NewScope(nil, root))
	if res == nil {
		return nil, literalErr
	}
	if inv, ok := res.(*lookup.Invalidor); ok {
		if cause := errors.Unwrap(inv); cause != nil {
			return nil, cause
		}
		return nil, inv
	}

	raw := res.Raw()
	if rawErr, ok := raw.(error); ok {
		return nil, rawErr
	}
	if raw == nil {
		return &pimtrace.SimpleNilValue{}, nil
	}
	if pv, ok := raw.(pimtrace.Value); ok {
		return pv, nil
	}
	return toPimtraceValue(raw)
}
