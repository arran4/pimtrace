package pimtrace

import (
	"fmt"
	mail2 "net/mail"
	"strconv"
	"strings"
	"time"
)

type SimpleStringValue string

func (s SimpleStringValue) Truthy() bool {
	return len(s) > 0
}

func (s SimpleStringValue) Elements() int {
	return 1
}

func (s SimpleStringValue) Length() int {
	return len(s)
}

func (s SimpleStringValue) Array() []Value {
	return []Value{s}
}

func (s SimpleStringValue) StringArray() []string {
	return []string{string(s)}
}

func (s SimpleStringValue) Less(jv Value) bool {
	switch jv := jv.(type) {
	case SimpleStringValue:
		return strings.Compare(string(s), string(jv)) < 0
	default:
		return strings.Compare(string(s), jv.String()) < 0
	}
}

func (s SimpleStringValue) Equal(jv Value) bool {
	switch jv := jv.(type) {
	case SimpleStringValue:
		return string(s) == string(jv)
	default:
		return s.String() == jv.String()
	}
}

func (s SimpleStringValue) Time() *time.Time {
	t, err := mail2.ParseDate(string(s))
	if err != nil || t.UnixNano() == 0 {
		return nil
	}
	return &t
}

func (s SimpleStringValue) Integer() *int {
	i, err := strconv.ParseInt(string(s), 10, 64)
	if err != nil {
		return nil
	}
	ii := int(i)
	return &ii
}

func (s SimpleStringValue) Float64() *float64 {
	i, err := strconv.ParseFloat(string(s), 64)
	if err != nil {
		return nil
	}
	ii := float64(i)
	return &ii
}

func (s SimpleStringValue) Type() Type {
	return String
}

func (s SimpleStringValue) String() string {
	return string(s)
}

var _ Value = SimpleStringValue("")

type SimpleNilValue struct{}

func (s *SimpleNilValue) Truthy() bool {
	return false
}

func (s *SimpleNilValue) Elements() int {
	return 0
}

func (s *SimpleNilValue) Length() int {
	return 0
}

func (s *SimpleNilValue) Array() []Value {
	return []Value{s}
}

func (s *SimpleNilValue) StringArray() []string {
	return []string{}
}

func (s *SimpleNilValue) Less(jv Value) bool {
	switch jv.(type) {
	case *SimpleNilValue:
		return false
	default:
		return strings.Compare(s.String(), jv.String()) < 0
	}
}

func (s *SimpleNilValue) Equal(jv Value) bool {
	switch jv.(type) {
	case *SimpleNilValue:
		return true
	default:
		return s.String() == jv.String()
	}
}

func (s *SimpleNilValue) Time() *time.Time {
	return nil
}

func (s *SimpleNilValue) Integer() *int {
	return nil
}

func (s *SimpleNilValue) Float64() *float64 {
	return nil
}

func (s *SimpleNilValue) Type() Type {
	return Nil
}

func (s *SimpleNilValue) String() string {
	return ""
}

var _ Value = (*SimpleNilValue)(nil)

type SimpleIntegerValue int

func (s SimpleIntegerValue) Truthy() bool {
	return s != 0
}

func (s SimpleIntegerValue) Elements() int {
	return 1
}

func (s SimpleIntegerValue) Length() int {
	return 1
}

func (s SimpleIntegerValue) Array() []Value {
	return []Value{s}
}

func (s SimpleIntegerValue) StringArray() []string {
	return []string{fmt.Sprint(s)}
}

func (s SimpleIntegerValue) Less(jv Value) bool {
	switch jv := jv.(type) {
	case SimpleIntegerValue:
		return s < jv
	default:
		return strings.Compare(s.String(), jv.String()) < 0
	}
}

func (s SimpleIntegerValue) Equal(jv Value) bool {
	switch jv := jv.(type) {
	case SimpleIntegerValue:
		return s == jv
	default:
		return s.String() == jv.String()
	}
}

func (s SimpleIntegerValue) Time() *time.Time {
	ut := time.Unix(int64(s), 0)
	return &ut
}

func (s SimpleIntegerValue) Integer() *int {
	si := int(s)
	return &si
}

func (s SimpleIntegerValue) Float64() *float64 {
	si := float64(s)
	return &si
}

func (s SimpleIntegerValue) Type() Type {
	return Integer
}

func (s SimpleIntegerValue) String() string {
	return fmt.Sprint(int(s))
}

var _ Value = SimpleIntegerValue(0)

type SimpleFloatValue float64

func (s SimpleFloatValue) Truthy() bool {
	return s != 0
}

func (s SimpleFloatValue) Elements() int {
	return 1
}

func (s SimpleFloatValue) Length() int {
	return 1
}

func (s SimpleFloatValue) Array() []Value {
	return []Value{s}
}

func (s SimpleFloatValue) StringArray() []string {
	return []string{s.String()}
}

func (s SimpleFloatValue) Less(jv Value) bool {
	if jf := jv.Float64(); jf != nil {
		return float64(s) < *jf
	}
	return strings.Compare(s.String(), jv.String()) < 0
}

func (s SimpleFloatValue) Equal(jv Value) bool {
	if jf := jv.Float64(); jf != nil {
		return float64(s) == *jf
	}
	return s.String() == jv.String()
}

func (s SimpleFloatValue) Time() *time.Time {
	ut := time.Unix(int64(s), 0)
	return &ut
}

func (s SimpleFloatValue) Integer() *int {
	si := int(s)
	return &si
}

func (s SimpleFloatValue) Float64() *float64 {
	sf := float64(s)
	return &sf
}

func (s SimpleFloatValue) Type() Type {
	return Float
}

func (s SimpleFloatValue) String() string {
	return strconv.FormatFloat(float64(s), 'f', -1, 64)
}

var _ Value = SimpleFloatValue(0)

type SimpleArrayValue []Value

func (s SimpleArrayValue) Truthy() bool {
	return len(s) > 0
}

func (s SimpleArrayValue) Elements() int {
	return len(s)
}

func (s SimpleArrayValue) Length() int {
	return len(s)
}

func (s SimpleArrayValue) Array() []Value {
	return s
}

func (s SimpleArrayValue) Less(jv Value) bool {
	switch jv := jv.(type) {
	case SimpleArrayValue:
		for i := 0; i < len(s) || i < len(jv); i++ {
			if len(s) >= i {
				return false
			}
			if len(jv) >= i {
				return true
			}
			if s[i].Less(jv[i]) {
				return true
			}
		}
		return false
	default:
		return strings.Compare(s.String(), jv.String()) < 0
	}
}

func (s SimpleArrayValue) Equal(jv Value) bool {
	switch jv := jv.(type) {
	case SimpleArrayValue:
		if len(s) != len(jv) {
			return false
		}
		for i := 0; i < len(s); i++ {
			if s[i] != jv[i] {
				return false
			}
		}
		return true
	default:
		return s.String() == jv.String()
	}
}

func (s SimpleArrayValue) Time() *time.Time {
	return nil
}

func (s SimpleArrayValue) Integer() *int {
	return nil
}

func (s SimpleArrayValue) Float64() *float64 {
	return nil
}

func (s SimpleArrayValue) Type() Type {
	return Array
}

func (s SimpleArrayValue) String() string {
	return fmt.Sprintf("%#v", s)
}

var _ Value = SimpleArrayValue(nil)

type Type int

const (
	String Type = iota
	Integer
	Array
	Nil
	Float
	Decimal
)

func (t Type) String() string {
	switch t {
	case String:
		return "String"
	case Integer:
		return "Integer"
	case Float:
		return "Float"
	case Array:
		return "Array"
	case Decimal:
		return "Decimal"
	}
	return "unknown"
}

type Value interface {
	Type() Type
	String() string
	Array() []Value
	Time() *time.Time
	Integer() *int
	Equal(jv Value) bool
	Less(jv Value) bool
	Elements() int
	Length() int
	Truthy() bool
	Float64() *float64
}

type Entry interface {
	Get(string) (Value, error)
}

type Data interface {
	Len() int
	Entry(n int) Entry
	Truncate(n int) Data
	SetEntry(n int, entry Entry) Data
	NewSelf() Data
}
