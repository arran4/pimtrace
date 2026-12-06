package tabledata

import (
	"errors"
	"fmt"
	"pimtrace"
	"strconv"
	"strings"
)

var (
	ErrKeyNotFound = errors.New("key not found")
)

type Header interface {
	Get(key string) string
}

type Row struct {
	Headers         map[string]int
	ColumnNames     []string
	CollisionPolicy pimtrace.CollisionPolicy
	Row             []pimtrace.Value
}

var _ pimtrace.Entry = (*Row)(nil)
var _ pimtrace.HasStringArray = (*Row)(nil)

func (s *Row) Self() *Row {
	return s
}

func (s *Row) Get(key string) (pimtrace.Value, error) {
	ks := strings.SplitN(key, ".", 2)
	switch ks[0] {
	case "sz", "sized":
		return pimtrace.SimpleIntegerValue(len(s.Row)), nil
	case "h", "header", "c", "column":
		if len(ks) < 2 {
			return nil, fmt.Errorf("table row %w: %s", ErrKeyNotFound, key)
		}
		v, found, err := LookupColumnValue(s.ColumnNames, s.Headers, s.Row, ks[1])
		if err != nil {
			return nil, err
		}
		if found {
			return v, nil
		}
		return nil, fmt.Errorf("table row %w: %s", ErrKeyNotFound, key)
	default:
		v, found, err := LookupColumnValue(s.ColumnNames, s.Headers, s.Row, key)
		if err != nil {
			return nil, err
		}
		if found {
			return v, nil
		}
		return nil, fmt.Errorf("table row %w: %s", ErrKeyNotFound, key)
	}
}

func (s *Row) SchemaFields() []pimtrace.FieldDescriptor {
	return OrderedSchemaFields(s.ColumnNames, s.Headers, "table")
}

var _ pimtrace.SchemaDescriber = (*Row)(nil)

func (s *Row) HeadersStringArray() []string {
	return OrderedHeaders(s.ColumnNames, s.Headers)
}

func (s *Row) StringArray(header []string) []string {
	return OrderedStringArray(s.ColumnNames, s.Headers, s.Row, header)
}

// EffectiveColumnNames returns resolved unique names for the row's ordered columns.
func (s *Row) EffectiveColumnNames(policy pimtrace.CollisionPolicy) ([]string, error) {
	names := OrderedHeaders(s.ColumnNames, s.Headers)
	return pimtrace.ResolveColumnNames(names, policy)
}

// LookupColumnValue resolves a column by exact name, 1-based positional syntax (#N or N when unambiguous),
// or deterministic best-effort alias (e.g. Amount_2), returning an ErrAmbiguousColumn error if a raw
// name matches more than one column position.
func LookupColumnValue(colNames []string, headers map[string]int, row []pimtrace.Value, name string) (pimtrace.Value, bool, error) {
	if len(colNames) > 0 {
		if strings.HasPrefix(name, "#") {
			if pos, err := strconv.Atoi(name[1:]); err == nil {
				if pos >= 1 && pos <= len(row) {
					return row[pos-1], true, nil
				}
				return nil, false, fmt.Errorf("positional column %s out of range (1..%d): %w", name, len(row), ErrKeyNotFound)
			}
		}

		var positions []int
		for i, c := range colNames {
			if c == name && i < len(row) {
				positions = append(positions, i)
			}
		}
		if len(positions) == 1 {
			return row[positions[0]], true, nil
		}
		if len(positions) > 1 {
			aliases, _ := pimtrace.ResolveColumnNames(colNames, pimtrace.CollisionPolicyBestEffort)
			var hints []string
			for _, idx := range positions {
				alias := ""
				if idx < len(aliases) {
					alias = aliases[idx]
				}
				hints = append(hints, fmt.Sprintf("c.#%d (%s)", idx+1, alias))
			}
			return nil, false, fmt.Errorf("%w %q matches %d columns (use %s)", pimtrace.ErrAmbiguousColumn, name, len(positions), strings.Join(hints, ", "))
		}

		// Fall back to resolved aliases (e.g. Amount_2) when raw names have duplicates.
		aliases, _ := pimtrace.ResolveColumnNames(colNames, pimtrace.CollisionPolicyBestEffort)
		for i, alias := range aliases {
			if alias == name && i < len(row) {
				return row[i], true, nil
			}
		}

		// Plain 1-based numeric fallback when no literal column has that name.
		if pos, err := strconv.Atoi(name); err == nil && pos >= 1 && pos <= len(row) {
			return row[pos-1], true, nil
		}
		return nil, false, nil
	}

	if n, ok := headers[name]; ok && n >= 0 && n < len(row) {
		return row[n], true, nil
	}
	return nil, false, nil
}

// OrderedHeaders returns raw column names in order, falling back safely to Headers map
// for manually constructed Row values without overflowing on sparse indices.
func OrderedHeaders(colNames []string, headers map[string]int) []string {
	if len(colNames) > 0 {
		out := make([]string, len(colNames))
		copy(out, colNames)
		return out
	}
	if len(headers) == 0 {
		return nil
	}
	maxIdx := -1
	for _, i := range headers {
		if i > maxIdx {
			maxIdx = i
		}
	}
	if maxIdx < 0 {
		return nil
	}
	result := make([]string, maxIdx+1)
	for h, i := range headers {
		if i >= 0 && i < len(result) {
			result[i] = h
		}
	}
	return result
}

// OrderedStringArray formats row values aligned to header, preserving duplicates positionally.
func OrderedStringArray(colNames []string, headers map[string]int, row []pimtrace.Value, header []string) []string {
	if len(header) == 0 {
		result := make([]string, len(row))
		for i, v := range row {
			if v != nil {
				result[i] = v.String()
			}
		}
		return result
	}

	if len(colNames) > 0 && len(header) == len(colNames) {
		sameOrder := true
		for i := range header {
			if header[i] != colNames[i] {
				sameOrder = false
				break
			}
		}
		if sameOrder {
			result := make([]string, len(row))
			for i, v := range row {
				if v != nil {
					result[i] = v.String()
				}
			}
			return result
		}
	}

	if len(colNames) > 0 {
		aliases, _ := pimtrace.ResolveColumnNames(colNames, pimtrace.CollisionPolicyBestEffort)
		seenCount := make(map[string]int, len(header))
		result := make([]string, 0, len(header))
		for _, h := range header {
			occ := seenCount[h]
			seenCount[h]++
			idx := findNthColumnIndex(colNames, aliases, h, occ)
			if idx >= 0 && idx < len(row) && row[idx] != nil {
				result = append(result, row[idx].String())
			} else {
				result = append(result, "")
			}
		}
		return result
	}

	result := make([]string, len(row))
	for i, v := range row {
		if v != nil {
			result[i] = v.String()
		}
	}
	return result
}

func findNthColumnIndex(colNames, aliases []string, name string, occ int) int {
	seen := 0
	for i, c := range colNames {
		if c == name {
			if seen == occ {
				return i
			}
			seen++
		}
	}
	for i, a := range aliases {
		if a == name {
			return i
		}
	}
	return -1
}

// OrderedSchemaFields produces ordered FieldDescriptors, using positional expressions
// when duplicate column names exist so every column remains discoverable and unambiguous.
func OrderedSchemaFields(colNames []string, headers map[string]int, component string) []pimtrace.FieldDescriptor {
	if len(colNames) > 0 {
		counts := make(map[string]int, len(colNames))
		for _, n := range colNames {
			counts[n]++
		}
		fields := make([]pimtrace.FieldDescriptor, 0, len(colNames))
		for i, n := range colNames {
			expr := "c." + n
			if counts[n] > 1 {
				expr = fmt.Sprintf("c.#%d", i+1)
			}
			fields = append(fields, pimtrace.FieldDescriptor{
				Name:            n,
				QueryExpression: expr,
				Component:       component,
			})
		}
		return fields
	}
	fields := make([]pimtrace.FieldDescriptor, 0, len(headers))
	for h := range headers {
		fields = append(fields, pimtrace.FieldDescriptor{
			Name:            h,
			QueryExpression: "c." + h,
			Component:       component,
		})
	}
	return fields
}

type Data []*Row

func (d Data) NewSelf() pimtrace.Data {
	return Data(make([]*Row, 0))
}

func (d Data) Truncate(n int) pimtrace.Data {
	d = (([]*Row)(d))[:n]
	return d
}

func (d Data) SetEntry(n int, entry pimtrace.Entry) pimtrace.Data {
	for n > len(d) {
		d = append((([]*Row)(d)), nil)
	}
	if n == len(d) {
		d = append(d, entry.(*Row))
	} else {
		(([]*Row)(d))[n] = entry.(*Row)
	}
	return d
}

func (d Data) Len() int {
	return len([]*Row(d))
}

func (d Data) Entry(n int) pimtrace.Entry {
	if n >= len([]*Row(d)) || n < 0 {
		return nil
	}
	return ([]*Row(d))[n]
}

func (d Data) Self() []*Row {
	return []*Row(d)
}

var _ pimtrace.Data = Data(nil)
