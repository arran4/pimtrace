package ast

import (
	"errors"
	"pimtrace"
	"pimtrace/dataformats/groupdata"
	"pimtrace/dataformats/tabledata"
	"pimtrace/funcs"
	"reflect"
	"strings"
	"testing"

	"github.com/arran4/go-evaluator"
)

func TestProjectionAndGrouping_DuplicateAndNormalizedCollisions(t *testing.T) {
	rows, err := tabledata.ReadCSV(strings.NewReader("A1,A2,Cat\n10,20,x\n5,30,x\n"), "csv", "norm.csv")
	if err != nil {
		t.Fatalf("ReadCSV: %v", err)
	}
	data := tabledata.Data(rows)

	t.Run("best-effort preserves normalized column name collisions without panic", func(t *testing.T) {
		// EntryExpression("c.A1").ColumnName() == "A-" and EntryExpression("c.A2").ColumnName() == "A-"
		tt := &TableTransformer{
			Columns: []*ColumnExpression{
				{Name: EntryExpression("c.A1").ColumnName(), Operation: EntryExpression("c.A1")},
				{Name: EntryExpression("c.A2").ColumnName(), Operation: EntryExpression("c.A2")},
			},
		}
		out, err := tt.Execute(data, &evaluator.Context{})
		if err != nil {
			t.Fatalf("TableTransformer.Execute: %v", err)
		}
		td := out.(tabledata.Data)
		if got := td[0].HeadersStringArray(); !reflect.DeepEqual(got, []string{"A-", "A-"}) {
			t.Errorf("HeadersStringArray = %v, want [A- A-]", got)
		}
		if got := td[0].StringArray(td[0].HeadersStringArray()); !reflect.DeepEqual(got, []string{"10", "20"}) {
			t.Errorf("StringArray = %v, want [10 20]", got)
		}
	})

	t.Run("strict rejects normalized duplicate projection names unless renamed with f.as", func(t *testing.T) {
		tt := &TableTransformer{
			Columns: []*ColumnExpression{
				{Name: EntryExpression("c.A1").ColumnName(), Operation: EntryExpression("c.A1")},
				{Name: EntryExpression("c.A2").ColumnName(), Operation: EntryExpression("c.A2")},
			},
		}
		ctx := &evaluator.Context{
			Variables: map[string]interface{}{ColumnPolicyKey: pimtrace.CollisionPolicyStrict},
		}
		_, err := tt.Execute(data, ctx)
		if !errors.Is(err, pimtrace.ErrDuplicateColumn) {
			t.Fatalf("expected ErrDuplicateColumn under strict policy, got %v", err)
		}

		// With explicit f.as disambiguation, strict succeeds
		as1 := &FunctionExpression{Function: "as", Args: []ValueExpression{EntryExpression("c.A1"), ConstantExpression("First")}}
		as2 := &FunctionExpression{Function: "as", Args: []ValueExpression{EntryExpression("c.A2"), ConstantExpression("Second")}}
		ttRenamed := &TableTransformer{
			Columns: []*ColumnExpression{
				{Name: as1.ColumnName(), Operation: as1},
				{Name: as2.ColumnName(), Operation: as2},
			},
		}
		out, err := ttRenamed.Execute(data, ctx)
		if err != nil {
			t.Fatalf("unexpected error with f.as disambiguation: %v", err)
		}
		td := out.(tabledata.Data)
		if got := td[0].HeadersStringArray(); !reflect.DeepEqual(got, []string{"First", "Second"}) {
			t.Errorf("HeadersStringArray = %v, want [First Second]", got)
		}
	})

	t.Run("group summary preserves duplicate projected columns and empty rows", func(t *testing.T) {
		gt := &GroupTransformer{
			Columns: []*ColumnExpression{
				{Name: "Cat", Operation: EntryExpression("c.Cat")},
				{Name: "Cat", Operation: EntryExpression("c.Cat")},
				{Name: "sum-A1", Operation: &FunctionExpression{Function: "sum", Args: []ValueExpression{EntryExpression("c.A1")}}},
			},
		}
		out, err := gt.Execute(data, &evaluator.Context{
			Functions: map[string]evaluator.Function{"as": &funcs.AsAdapter{}},
		})
		if err != nil {
			t.Fatalf("GroupTransformer.Execute: %v", err)
		}
		gd := out.(groupdata.Data)
		if len(gd) != 1 {
			t.Fatalf("expected 1 group, got %d", len(gd))
		}
		if got := gd[0].HeadersStringArray(); !reflect.DeepEqual(got, []string{"Cat", "Cat", "sum-A1"}) {
			t.Errorf("group headers = %v, want [Cat Cat sum-A1]", got)
		}

		// Empty input rows
		emptyOut, err := gt.Execute(tabledata.Data{}, &evaluator.Context{})
		if err != nil {
			t.Fatalf("empty GroupTransformer.Execute: %v", err)
		}
		if emptyOut.Len() != 0 {
			t.Errorf("expected 0 groups for empty input, got %d", emptyOut.Len())
		}
	})
}
