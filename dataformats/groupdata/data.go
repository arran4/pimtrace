package groupdata

import (
	"errors"
	"fmt"
	"pimtrace"
	"pimtrace/dataformats/tabledata"
	"strings"
)

var (
	ErrKeyNotFound = errors.New("key not found")
)

type Row struct {
	Headers         map[string]int
	ColumnNames     []string
	CollisionPolicy pimtrace.CollisionPolicy
	Row             []pimtrace.Value
	Contents        pimtrace.Data
}

var _ pimtrace.Entry = (*Row)(nil)
var _ pimtrace.HasStringArray = (*Row)(nil)

type Header interface {
	Get(key string) string
}

func (s *Row) Self() *Row {
	return s
}

func (s *Row) HeadersStringArray() []string {
	return tabledata.OrderedHeaders(s.ColumnNames, s.Headers)
}

func (s *Row) StringArray(header []string) []string {
	return tabledata.OrderedStringArray(s.ColumnNames, s.Headers, s.Row, header)
}

func (s *Row) SchemaFields() []pimtrace.FieldDescriptor {
	return tabledata.OrderedSchemaFields(s.ColumnNames, s.Headers, "group")
}

func (s *Row) EffectiveColumnNames(policy pimtrace.CollisionPolicy) ([]string, error) {
	names := tabledata.OrderedHeaders(s.ColumnNames, s.Headers)
	return pimtrace.ResolveColumnNames(names, policy)
}

func (s *Row) Get(key string) (pimtrace.Value, error) {
	ks := strings.SplitN(key, ".", 2)
	switch ks[0] {
	case "sz", "sized":
		return pimtrace.SimpleIntegerValue(s.Contents.Len()), nil
	case "h", "header", "c", "column":
		if len(ks) < 2 {
			return nil, fmt.Errorf("group row %w: %s", ErrKeyNotFound, key)
		}
		v, found, err := tabledata.LookupColumnValue(s.ColumnNames, s.Headers, s.Row, ks[1])
		if err != nil {
			return nil, err
		}
		if found {
			return v, nil
		}
		fallthrough
	default:
		v, found, err := tabledata.LookupColumnValue(s.ColumnNames, s.Headers, s.Row, key)
		if err != nil {
			return nil, err
		}
		if found {
			return v, nil
		}
		var r []pimtrace.Value
		for i := 0; i < s.Contents.Len(); i++ {
			sr := s.Contents.Entry(i)
			if sr == nil {
				continue
			}
			g, err := sr.Get(key)
			if err != nil {
				return nil, fmt.Errorf("group row %w: %s", ErrKeyNotFound, key)
			}
			r = append(r, g)
		}
		return pimtrace.SimpleArrayValue(r), nil
	}
}

type Data []*Row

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

func (d Data) NewSelf() pimtrace.Data {
	return Data(make([]*Row, 0))
}

var _ pimtrace.Data = Data(nil)
