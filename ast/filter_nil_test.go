package ast_test

import (
	"pimtrace"
	"pimtrace/ast"
	"pimtrace/dataformats/maildata"
	"strings"
	"testing"

	"github.com/arran4/go-evaluator"
)

type sliceData []pimtrace.Entry

func (s sliceData) Len() int                     { return len(s) }
func (s sliceData) Entry(n int) pimtrace.Entry   { return s[n] }
func (s sliceData) Truncate(n int) pimtrace.Data { return s[:n] }
func (s sliceData) SetEntry(n int, e pimtrace.Entry) pimtrace.Data {
	s[n] = e
	return s
}
func (s sliceData) NewSelf() pimtrace.Data { return sliceData{} }

func TestFilter_NilAndTypedNilEntries(t *testing.T) {
	q := &evaluator.Query{
		Expression: &evaluator.ComparisonExpression{
			Operation: "eq",
			LHS:       ast.EntryExpression("h.Subject"),
			RHS:       ast.ConstantExpression("Test"),
		},
	}
	ctx := &evaluator.Context{}

	// Note on the historical issue #56 panic diagnosis:
	// Appending a nil slice (ms = append(ms, nilSlice...)) does NOT insert a nil element
	// into the result slice. The real Filter panic occurs only when an explicit nil or
	// typed-nil pointer element already exists in Data and enters Filter/evaluator.
	t.Run("appending nil slice does not insert nil element (distinct from defensive guard below)", func(t *testing.T) {
		var ms []*maildata.MailWithSource
		var nilSlice []*maildata.MailWithSource
		ms = append(ms, nilSlice...)
		if len(ms) != 0 {
			t.Fatalf("expected 0 elements after appending nil slice, got %d", len(ms))
		}
		if _, err := ast.Filter(maildata.Data(ms), q, ctx); err != nil {
			t.Fatalf("unexpected error filtering empty maildata.Data: %v", err)
		}
	})

	t.Run("truly nil interface entry returns controlled error instead of panic", func(t *testing.T) {
		d := sliceData{nil}
		_, err := ast.Filter(d, q, ctx)
		if err == nil {
			t.Fatalf("expected error for nil entry, got nil")
		}
		if !strings.Contains(err.Error(), "nil entry at index 0") {
			t.Errorf("unexpected error message: %v", err)
		}
	})

	t.Run("typed nil MailWithSource entry returns controlled error instead of panic", func(t *testing.T) {
		var typedNil *maildata.MailWithSource
		d := maildata.Data{typedNil}
		_, err := ast.Filter(d, q, ctx)
		if err == nil {
			t.Fatalf("expected error for typed nil entry, got nil")
		}
		if !strings.Contains(err.Error(), "nil entry at index 0") {
			t.Errorf("unexpected error message: %v", err)
		}
	})
}
