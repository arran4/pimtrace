package funcs

import (
	"errors"
	"math"
	"pimtrace"
	"pimtrace/dataformats/groupdata"
	"pimtrace/dataformats/tabledata"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestSum_Run(t *testing.T) {
	s := Sum[ValueExpression]{}

	// Helper to create a groupdata.Row with n items
	createGroupRow := func(values ...int) *groupdata.Row {
		rows := make([]*tabledata.Row, len(values))
		for i, v := range values {
			rows[i] = &tabledata.Row{
				Headers: map[string]int{"val": 0},
				Row:     []pimtrace.Value{pimtrace.SimpleIntegerValue(v)},
			}
		}
		return &groupdata.Row{
			Contents: tabledata.Data(rows),
		}
	}

	for _, test := range []struct {
		Name      string
		Input     pimtrace.Entry
		InputArgs []ValueExpression
		Output    pimtrace.Value
		Err       error
	}{
		{
			Name:      "Sum Integer Column",
			Input:     createGroupRow(10, 20, 30),
			InputArgs: []ValueExpression{EntryExpression("c.val")},
			Output:    pimtrace.SimpleIntegerValue(60),
			Err:       nil,
		},
		{
			Name:      "No Args (Returns 1)",
			Input:     createGroupRow(10, 20, 30),
			InputArgs: []ValueExpression{},
			Output:    pimtrace.SimpleIntegerValue(1),
			Err:       nil,
		},
		{
			Name: "Not a groupdata.Row (Returns 1)",
			Input: &tabledata.Row{
				Headers: map[string]int{"val": 0},
				Row:     []pimtrace.Value{pimtrace.SimpleIntegerValue(1)},
			},
			InputArgs: []ValueExpression{EntryExpression("c.val")},
			Output:    pimtrace.SimpleIntegerValue(1),
			Err:       nil,
		},
		{
			Name:      "Empty Group (Returns 0)",
			Input:     createGroupRow(),
			InputArgs: []ValueExpression{EntryExpression("c.val")},
			Output:    pimtrace.SimpleIntegerValue(0),
			Err:       nil,
		},
	} {
		t.Run(test.Name, func(t *testing.T) {
			res, err := s.Run(test.Input, test.InputArgs, nil)
			if (err != nil) != (test.Err != nil) || (err != nil && !errors.Is(err, test.Err)) {
				if test.Err == nil {
					t.Errorf("Got error when wanted none: %s", err)
				} else if err == nil {
					t.Errorf("Didn't get an error when we were expecting one: %s", test.Err)
				} else {
					t.Errorf("Got %s expected: %s", err, test.Err)
				}
			}
			if err != nil {
				return
			}
			if diff := cmp.Diff(test.Output, res); diff != "" {
				t.Errorf("Outputs differ: %s", diff)
			}
		})
	}
}

func TestSum_DecimalMixedAndPolicies(t *testing.T) {
	s := Sum[ValueExpression]{}
	makeGroup := func(vals ...pimtrace.Value) *groupdata.Row {
		rows := make([]*tabledata.Row, len(vals))
		for i, v := range vals {
			rows[i] = &tabledata.Row{
				Headers: map[string]int{"val": 0},
				Row:     []pimtrace.Value{v},
			}
		}
		return &groupdata.Row{Contents: tabledata.Data(rows)}
	}

	t.Run("CSV integer strings preserve SimpleIntegerValue", func(t *testing.T) {
		res, err := s.Run(makeGroup(pimtrace.SimpleStringValue("100"), pimtrace.SimpleStringValue("50")), []ValueExpression{EntryExpression("c.val")}, nil)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if iv, ok := res.(pimtrace.SimpleIntegerValue); !ok || int(iv) != 150 {
			t.Fatalf("got %T(%v), want SimpleIntegerValue(150)", res, res)
		}
	})

	t.Run("CSV decimal strings 100.25 + 50.25 -> 150.5", func(t *testing.T) {
		res, err := s.Run(makeGroup(pimtrace.SimpleStringValue("100.25"), pimtrace.SimpleStringValue("50.25")), []ValueExpression{EntryExpression("c.val")}, nil)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if res.Type() != pimtrace.Decimal || res.String() != "150.5" {
			t.Fatalf("got %s(%q), want Decimal(150.5)", res.Type(), res.String())
		}
	})

	t.Run("mixed integer and decimal 100 + 50.5 -> 150.5", func(t *testing.T) {
		res, err := s.Run(makeGroup(pimtrace.SimpleIntegerValue(100), pimtrace.SimpleStringValue("50.5")), []ValueExpression{EntryExpression("c.val")}, nil)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if res.Type() != pimtrace.Decimal || res.String() != "150.5" {
			t.Fatalf("got %s(%q), want Decimal(150.5)", res.Type(), res.String())
		}
	})

	t.Run("exact decimal 0.1 + 0.2 == 0.3", func(t *testing.T) {
		res, err := s.Run(makeGroup(pimtrace.SimpleStringValue("0.1"), pimtrace.SimpleStringValue("0.2")), []ValueExpression{EntryExpression("c.val")}, nil)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if res.Type() != pimtrace.Decimal || res.String() != "0.3" {
			t.Fatalf("got %s(%q), want Decimal(0.3)", res.Type(), res.String())
		}
	})

	t.Run("typed SimpleFloatValue preserves fractions", func(t *testing.T) {
		res, err := s.Run(makeGroup(pimtrace.SimpleFloatValue(150.50), pimtrace.SimpleIntegerValue(10)), []ValueExpression{EntryExpression("c.val")}, nil)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if res.String() != "160.5" {
			t.Fatalf("got %q, want 160.5", res.String())
		}
	})

	t.Run("mixed sign and blanks skipped", func(t *testing.T) {
		res, err := s.Run(makeGroup(
			pimtrace.SimpleStringValue("10.50"),
			pimtrace.SimpleStringValue(""),
			&pimtrace.SimpleNilValue{},
			pimtrace.SimpleStringValue("-2.25"),
		), []ValueExpression{EntryExpression("c.val")}, nil)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if res.String() != "8.25" {
			t.Fatalf("got %q, want 8.25", res.String())
		}
	})

	t.Run("nonnumeric and nonfinite inputs return errors", func(t *testing.T) {
		for _, bad := range []pimtrace.Value{
			pimtrace.SimpleStringValue("not-a-number"),
			pimtrace.SimpleFloatValue(math.NaN()),
			pimtrace.SimpleFloatValue(math.Inf(1)),
		} {
			_, err := s.Run(makeGroup(pimtrace.SimpleIntegerValue(10), bad), []ValueExpression{EntryExpression("c.val")}, nil)
			if err == nil {
				t.Errorf("expected error for input %v, got nil", bad)
			}
		}
	})

	t.Run("integer overflow returns ErrNumericOverflow instead of wrapping", func(t *testing.T) {
		_, err := s.Run(makeGroup(pimtrace.SimpleIntegerValue(math.MaxInt), pimtrace.SimpleIntegerValue(1)), []ValueExpression{EntryExpression("c.val")}, nil)
		if !errors.Is(err, pimtrace.ErrNumericOverflow) {
			t.Fatalf("expected ErrNumericOverflow, got %v", err)
		}
	})
}
