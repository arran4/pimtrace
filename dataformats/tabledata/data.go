package tabledata

import (
	"errors"
	"fmt"
	"pimtrace"
	"strings"
)

var (
	ErrKeyNotFound = errors.New("key not found")
)

type Header interface {
	Get(key string) string
}

type Row struct {
	Headers map[string]int
	Row     []pimtrace.Value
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
		ks = ks[1:]
		fallthrough
	default:
		if len(ks) > 0 {
			if n, ok := s.Headers[ks[0]]; ok {
				return s.Row[n], nil
			}
		}
		return nil, fmt.Errorf("table row %w: %s", ErrKeyNotFound, key)
	}
}

func (s *Row) SchemaFields() []pimtrace.FieldDescriptor {
	var fields []pimtrace.FieldDescriptor
	for h := range s.Headers {
		fields = append(fields, pimtrace.FieldDescriptor{
			Name:            h,
			QueryExpression: "c." + h,
			Component:       "table",
		})
	}
	return fields
}

var _ pimtrace.SchemaDescriber = (*Row)(nil)

func (s *Row) HeadersStringArray() (result []string) {
	result = make([]string, len(s.Headers))
	for h, i := range s.Headers {
		result[i] = h
	}
	return
}

func (s *Row) StringArray(header []string) (result []string) {
	for _, v := range s.Row {
		result = append(result, v.String())
	}
	return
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
