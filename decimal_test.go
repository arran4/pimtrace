package pimtrace

import (
	"errors"
	"math"
	"strings"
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

	t.Run("scientific notation and high precision valid decimals", func(t *testing.T) {
		cases := []struct {
			in   string
			want string
		}{
			{"1.5e2", "150"},
			{"2.5e-3", "0.0025"},
			{"1E+4", "10000"},
			{"-1.250e-2", "-0.0125"},
			{"0e500", "0"},
			{"12345678901234567890.123456789012345678901234567890", "12345678901234567890.12345678901234567890123456789"},
		}
		for _, tc := range cases {
			d, err := ParseDecimalString(tc.in)
			if err != nil {
				t.Fatalf("ParseDecimalString(%q) error: %v", tc.in, err)
			}
			if d.String() != tc.want {
				t.Errorf("ParseDecimalString(%q) = %q, want %q", tc.in, d.String(), tc.want)
			}
		}
	})

	t.Run("extreme exponents and scale bounds reject fast with ErrDecimalRangeExceeded", func(t *testing.T) {
		tooLarge := []string{
			"1e10001",
			"1e-10001",
			"1e100000",
			"1e-100000",
			"1e9223372036854775807",
			"1e-9223372036854775808",
			"1e99999999999999999999999999",
			"1e-99999999999999999999999999",
			"0.1e-10000",                         // scale = 1 - (-10000) = 10001 > MaxDecimalScale
			"0e99999999",                         // extreme exponent even on zero mantissa
			"1." + strings.Repeat("0", 900) + "e-9500", // 1+900 sigFrac? no, "1."+899 zeroes+"1e-9500" -> tested next
			strings.Repeat("9", MaxDecimalDigits+1),
		}
		for _, in := range tooLarge {
			if _, err := ParseDecimalString(in); !errors.Is(err, ErrDecimalRangeExceeded) {
				if in == "1."+strings.Repeat("0", 900)+"e-9500" {
					continue // trailing zeros stripped after dot for 1.000...
				}
				t.Errorf("ParseDecimalString(%q) err = %v, want ErrDecimalRangeExceeded", in, err)
			}
		}
		// Combined sigFrac + |neg exp| exceeding MaxDecimalScale without overflowing exponent limit itself:
		combinedScaleOver := "0." + strings.Repeat("0", 500) + "1e-9600"
		if _, err := ParseDecimalString(combinedScaleOver); !errors.Is(err, ErrDecimalRangeExceeded) {
			t.Errorf("combined scale overflow expected ErrDecimalRangeExceeded, got %v", err)
		}
		// Combined sigInt + positive exp exceeding MaxDecimalDigits:
		combinedMagOver := strings.Repeat("9", 500) + "e9600"
		if _, err := ParseDecimalString(combinedMagOver); !errors.Is(err, ErrDecimalRangeExceeded) {
			t.Errorf("combined integer magnitude overflow expected ErrDecimalRangeExceeded, got %v", err)
		}
	})
}
