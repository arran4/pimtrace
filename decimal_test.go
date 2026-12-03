package pimtrace

import (
	"errors"
	"math"
	"testing"
)

func TestSimpleDecimalValue_AndParsing(t *testing.T) {
	t.Run("exact 0.1 + 0.2 == 0.3", func(t *testing.T) {
		a, err := ParseDecimalString("0.1")
		if err != nil {
			t.Fatal(err)
		}
		b, err := ParseDecimalString("0.2")
		if err != nil {
			t.Fatal(err)
		}
		sum := a.Add(b)
		if sum.String() != "0.3" {
			t.Fatalf("0.1 + 0.2 = %q, want 0.3", sum.String())
		}
		if sum.ExactNumber() != "0.3" {
			t.Errorf("ExactNumber() = %q, want 0.3", sum.ExactNumber())
		}
		jb, err := sum.MarshalJSON()
		if err != nil || string(jb) != "0.3" {
			t.Errorf("MarshalJSON() = %q, %v; want 0.3", string(jb), err)
		}
	})

	t.Run("trailing zeroes normalize", func(t *testing.T) {
		d, err := ParseDecimalString("150.5000")
		if err != nil {
			t.Fatal(err)
		}
		if d.String() != "150.5" {
			t.Errorf("150.5000 normalized to %q, want 150.5", d.String())
		}
		d2, err := ParseDecimalString("10.00")
		if err != nil {
			t.Fatal(err)
		}
		if d2.String() != "10" {
			t.Errorf("10.00 normalized to %q, want 10", d2.String())
		}
	})

	t.Run("blank and nil are missing, nonnumeric and nonfinite error", func(t *testing.T) {
		for _, v := range []Value{nil, &SimpleNilValue{}, SimpleStringValue(""), SimpleStringValue("   ")} {
			_, isBlank, _, err := ParseExactNumeric(v)
			if err != nil || !isBlank {
				t.Errorf("ParseExactNumeric(%v) = isBlank:%v err:%v; want isBlank=true, err=nil", v, isBlank, err)
			}
		}

		for _, bad := range []Value{
			SimpleStringValue("abc"),
			SimpleStringValue("$15.00"),
			SimpleStringValue("NaN"),
			SimpleStringValue("Inf"),
			SimpleFloatValue(math.NaN()),
			SimpleFloatValue(math.Inf(1)),
			SimpleFloatValue(math.Inf(-1)),
		} {
			_, _, _, err := ParseExactNumeric(bad)
			if err == nil {
				t.Errorf("expected error for %v, got nil", bad)
			}
			if !errors.Is(err, ErrNonNumericValue) && !errors.Is(err, ErrNonFiniteNumber) {
				t.Errorf("unexpected error type for %v: %v", bad, err)
			}
		}
	})
}
