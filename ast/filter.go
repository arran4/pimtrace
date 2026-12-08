package ast

import (
	"fmt"
	"pimtrace"
	"reflect"

	"github.com/arran4/go-evaluator"
)

type evaluatorEntryWrapper struct {
	pimtrace.Entry
}

func (e evaluatorEntryWrapper) Get(name string) (interface{}, error) {
	return e.Entry.Get(name)
}

func isNilEntry(e pimtrace.Entry) bool {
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

func Filter(d pimtrace.Data, expression *evaluator.Query, ctx *evaluator.Context) (pimtrace.Data, error) {
	i, o := 0, 0
	for i+o < d.Len() {
		e := d.Entry(i + o)
		if isNilEntry(e) {
			return nil, fmt.Errorf("filter: nil entry at index %d (%T)", i+o, e)
		}
		keep, err := expression.Evaluate(evaluatorEntryWrapper{e}, ctx)
		if err != nil {
			return nil, err
		}
		if o > 0 {
			d = d.SetEntry(i, e)
		}
		if !keep {
			o++
		} else {
			i++
		}
	}
	if o > 0 {
		d = d.Truncate(i)
	}
	return d, nil
}
