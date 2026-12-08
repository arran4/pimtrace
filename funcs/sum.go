package funcs

import (
	"fmt"
	"math"
	"math/big"
	"pimtrace"
	"pimtrace/dataformats/groupdata"

	"github.com/arran4/go-evaluator"
)

type Sum[T ValueExpression] struct{}

var _ Function[ValueExpression] = Sum[ValueExpression]{}

func (c Sum[T]) Name() string {
	return "sum"
}

func (c Sum[T]) Arguments() []ArgumentList {
	return []ArgumentList{
		{
			Description: "Returns integer 1",
		},
		{
			Args:        []Argument{Any},
			Description: "Returns the exact integer or decimal sum of numeric values (skipping blank/null values; failing on non-numeric or non-finite inputs and integer overflow)",
		},
	}
}

func (c Sum[T]) Run(d pimtrace.Entry, args []T, ctx *evaluator.Context) (pimtrace.Value, error) {
	if len(args) == 0 {
		return pimtrace.SimpleIntegerValue(1), nil
	}
	dd, ok := d.(*groupdata.Row)
	if !ok {
		return pimtrace.SimpleIntegerValue(1), nil
	}

	acc := pimtrace.NewSimpleDecimalValue(big.NewInt(0), 0)
	hadFraction := false

	for i := 0; i < dd.Contents.Len(); i++ {
		e := dd.Contents.Entry(i)
		r, err := args[0].Execute(e, ctx)
		if err != nil {
			return nil, err
		}
		dec, isBlank, hasFrac, err := pimtrace.ParseExactNumeric(r)
		if err != nil {
			return nil, fmt.Errorf("sum row %d: %w", i+1, err)
		}
		if isBlank {
			continue
		}
		if hasFrac {
			hadFraction = true
		}
		acc = acc.Add(dec)
	}

	if !hadFraction && acc.Scale() == 0 {
		c := acc.Coeff()
		if !c.IsInt64() {
			return nil, fmt.Errorf("sum: %w: %s", pimtrace.ErrNumericOverflow, acc.String())
		}
		i64 := c.Int64()
		if i64 < math.MinInt || i64 > math.MaxInt {
			return nil, fmt.Errorf("sum: %w: %s", pimtrace.ErrNumericOverflow, acc.String())
		}
		return pimtrace.SimpleIntegerValue(int(i64)), nil
	}
	return acc, nil
}
