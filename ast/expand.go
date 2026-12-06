package ast

import (
	"fmt"
	"io"
	"pimtrace"
	"pimtrace/dataformats/tabledata"
	"strings"

	"github.com/arran4/go-evaluator"
)

// ExpandedEntry pairs a parent record with one expanded child item while
// preserving parent identity and ordering index.
type ExpandedEntry struct {
	Parent     pimtrace.Entry
	Child      pimtrace.Value
	ChildEntry pimtrace.Entry
	ChildIndex int
}

var (
	_ pimtrace.Entry          = (*ExpandedEntry)(nil)
	_ pimtrace.HasStringArray = (*ExpandedEntry)(nil)
)

func (e *ExpandedEntry) Get(key string) (pimtrace.Value, error) {
	ks := strings.SplitN(key, ".", 2)
	switch ks[0] {
	case "child_index", "index":
		if len(ks) > 1 && ks[1] != "" {
			return nil, fmt.Errorf("expanded entry get key not found: %s", key)
		}
		return pimtrace.SimpleIntegerValue(e.ChildIndex), nil
	case "parent":
		if len(ks) < 2 || ks[1] == "" {
			return nil, fmt.Errorf("expanded entry get header error: %s", key)
		}
		if e.Parent == nil {
			return nil, fmt.Errorf("expanded entry get key not found: %s", key)
		}
		return e.Parent.Get(ks[1])
	case "child":
		if len(ks) == 1 || ks[1] == "" {
			if e.Child != nil {
				return e.Child, nil
			}
			return &pimtrace.SimpleNilValue{}, nil
		}
		if e.ChildEntry != nil {
			return e.ChildEntry.Get(ks[1])
		}
		return nil, fmt.Errorf("expanded entry get key not found: %s", key)
	default:
		if e.Parent != nil {
			return e.Parent.Get(key)
		}
		return nil, fmt.Errorf("expanded entry get key not found: %s", key)
	}
}

func (e *ExpandedEntry) HeadersStringArray() []string {
	var headers []string
	headers = append(headers, "child_index")
	if hsa, ok := e.Parent.(pimtrace.HasStringArray); ok {
		for _, h := range hsa.HeadersStringArray() {
			headers = append(headers, "parent."+h)
		}
	}
	if hsa, ok := e.Child.(pimtrace.HasStringArray); ok {
		for _, h := range hsa.HeadersStringArray() {
			headers = append(headers, "child."+h)
		}
	} else {
		headers = append(headers, "child")
	}
	return headers
}

func (e *ExpandedEntry) StringArray(headers []string) []string {
	out := make([]string, 0, len(headers))
	for _, h := range headers {
		if h == "child_index" {
			out = append(out, fmt.Sprint(e.ChildIndex))
			continue
		}
		if val, err := e.Get(h); err == nil && val != nil {
			out = append(out, val.String())
			continue
		}
		// Try parent.p.<Header> fallback when HeadersStringArray listed parent.<PROP>
		if strings.HasPrefix(h, "parent.") && !strings.HasPrefix(h, "parent.p.") && !strings.HasPrefix(h, "parent.c.") && !strings.HasPrefix(h, "parent.h.") {
			if val, err := e.Get("parent.p." + strings.TrimPrefix(h, "parent.")); err == nil && val != nil {
				out = append(out, val.String())
				continue
			}
		}
		if strings.HasPrefix(h, "child.") && !strings.HasPrefix(h, "child.p.") && !strings.HasPrefix(h, "child.c.") && !strings.HasPrefix(h, "child.h.") {
			if val, err := e.Get("child.p." + strings.TrimPrefix(h, "child.")); err == nil && val != nil {
				out = append(out, val.String())
				continue
			}
		}
		out = append(out, "")
	}
	return out
}

// ExpandedData holds rows produced by ExpandTransformer.
type ExpandedData []*ExpandedEntry

var (
	_ pimtrace.Data               = ExpandedData(nil)
	_ pimtrace.CSVOutputCapable   = ExpandedData(nil)
	_ pimtrace.TableOutputCapable = ExpandedData(nil)
)

func (ed ExpandedData) Len() int { return len(ed) }

func (ed ExpandedData) Entry(n int) pimtrace.Entry {
	if n < 0 || n >= len(ed) {
		return nil
	}
	return ed[n]
}

func (ed ExpandedData) Truncate(n int) pimtrace.Data {
	if n < 0 {
		n = 0
	}
	if n > len(ed) {
		n = len(ed)
	}
	return ed[:n]
}

func (ed ExpandedData) SetEntry(n int, entry pimtrace.Entry) pimtrace.Data {
	for n > len(ed) {
		ed = append(ed, nil)
	}
	ee, _ := entry.(*ExpandedEntry)
	if n == len(ed) {
		return append(ed, ee)
	}
	ed[n] = ee
	return ed
}

func (ed ExpandedData) NewSelf() pimtrace.Data {
	return ExpandedData(make([]*ExpandedEntry, 0))
}

func (ed ExpandedData) WriteCSVFile(fName string) error {
	return pimtrace.WriteFileWrapper("CSV", fName, ed.WriteCSVStream)
}

func (ed ExpandedData) WriteCSVStream(f io.Writer, _ string) error {
	return tabledata.WriteCsv(ed, f)
}

func (ed ExpandedData) WriteTableFile(fName string) error {
	return pimtrace.WriteFileWrapper("Table", fName, ed.WriteTableStream)
}

func (ed ExpandedData) WriteTableStream(f io.Writer, _ string) error {
	return tabledata.WriteTable(ed, f)
}

// ExpandTransformer explicitly unnests a collection expression per parent entry
// into parent+child pairs while preserving parent identity and exact child cardinality
// (zero children emit zero rows).
type ExpandTransformer struct {
	Expression ValueExpression
}

func (e *ExpandTransformer) PreferredOutputFormat() string {
	return "table"
}

var _ Operation = (*ExpandTransformer)(nil)

func (e *ExpandTransformer) Execute(d pimtrace.Data, ctx *evaluator.Context) (pimtrace.Data, error) {
	if d == nil {
		return ExpandedData(nil), nil
	}
	if e.Expression == nil {
		return nil, fmt.Errorf("expand requires a collection expression")
	}
	out := make(ExpandedData, 0)
	for i := 0; i < d.Len(); i++ {
		parent := d.Entry(i)
		val, err := e.Expression.Execute(parent, ctx)
		if err != nil {
			if isMissingFieldError(err) {
				continue
			}
			return nil, fmt.Errorf("expand row %d: %w", i, err)
		}
		if val == nil || val.Type() == pimtrace.Nil {
			continue
		}
		var items []pimtrace.Value
		if val.Type() == pimtrace.Array {
			items = val.Array()
		} else {
			items = []pimtrace.Value{val}
		}
		for idx, item := range items {
			ce, _ := item.(pimtrace.Entry)
			out = append(out, &ExpandedEntry{
				Parent:     parent,
				Child:      item,
				ChildEntry: ce,
				ChildIndex: idx,
			})
		}
	}
	return out, nil
}
