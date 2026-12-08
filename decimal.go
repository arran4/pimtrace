package pimtrace

import (
	"errors"
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"
	"time"
)

const (
	// MaxDecimalExponent bounds accepted base-10 exponents in parsed decimal strings
	// to prevent huge big.Int allocations from malformed or adversarial inputs.
	MaxDecimalExponent = 10000
	// MaxDecimalScale bounds the resulting fractional digit count in parsed decimals.
	MaxDecimalScale = 10000
	// MaxDecimalDigits bounds the total integer+fractional digit length of parsed decimals.
	MaxDecimalDigits = 10000
)

var (
	// ErrNonNumericValue indicates an input could not be parsed as a finite decimal number.
	ErrNonNumericValue = errors.New("non-numeric value")
	// ErrNonFiniteNumber indicates NaN or +/-Inf was encountered where a finite number is required.
	ErrNonFiniteNumber = errors.New("non-finite float")
	// ErrNumericOverflow indicates an integer calculation exceeded platform int bounds.
	ErrNumericOverflow = errors.New("integer overflow")
	// ErrDecimalRangeExceeded indicates an exponent or scale exceeds documented resource limits.
	ErrDecimalRangeExceeded = errors.New("decimal exponent or precision out of supported range")
)

// ExactNumberProvider exposes an exact base-10 lexical representation for numeric values
// (used by exact JSON/TSV serialization without routing through binary float64).
type ExactNumberProvider interface {
	ExactNumber() string
}

// SimpleDecimalValue represents an arbitrary-precision base-10 decimal value: coeff * 10^(-scale).
// Trailing fractional zeroes are normalized (e.g., 150.50 -> 150.5, 1.00 -> 1).
type SimpleDecimalValue struct {
	coeff *big.Int
	scale int
}

var _ Value = SimpleDecimalValue{}
var _ ExactNumberProvider = SimpleDecimalValue{}

// NewSimpleDecimalValue constructs a normalized SimpleDecimalValue from coeff * 10^(-scale).
func NewSimpleDecimalValue(coeff *big.Int, scale int) SimpleDecimalValue {
	c := new(big.Int)
	if coeff != nil {
		c.Set(coeff)
	}
	if c.Sign() == 0 {
		return SimpleDecimalValue{coeff: big.NewInt(0), scale: 0}
	}
	if scale < 0 {
		pow := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(-scale)), nil)
		c.Mul(c, pow)
		scale = 0
	}
	ten := big.NewInt(10)
	rem := new(big.Int)
	quo := new(big.Int)
	for scale > 0 {
		quo.QuoRem(c, ten, rem)
		if rem.Sign() != 0 {
			break
		}
		c.Set(quo)
		scale--
	}
	return SimpleDecimalValue{coeff: c, scale: scale}
}

// Scale returns the normalized number of digits after the decimal point.
func (s SimpleDecimalValue) Scale() int {
	return s.scale
}

// Coeff returns a copy of the scaled integer coefficient.
func (s SimpleDecimalValue) Coeff() *big.Int {
	if s.coeff == nil {
		return big.NewInt(0)
	}
	return new(big.Int).Set(s.coeff)
}

// Add returns the exact decimal sum s + other.
func (s SimpleDecimalValue) Add(other SimpleDecimalValue) SimpleDecimalValue {
	ac := s.Coeff()
	bc := other.Coeff()
	targetScale := s.scale
	if other.scale > targetScale {
		targetScale = other.scale
	}
	ten := big.NewInt(10)
	if s.scale < targetScale {
		mul := new(big.Int).Exp(ten, big.NewInt(int64(targetScale-s.scale)), nil)
		ac.Mul(ac, mul)
	}
	if other.scale < targetScale {
		mul := new(big.Int).Exp(ten, big.NewInt(int64(targetScale-other.scale)), nil)
		bc.Mul(bc, mul)
	}
	sum := new(big.Int).Add(ac, bc)
	return NewSimpleDecimalValue(sum, targetScale)
}

// Cmp performs an exact numeric comparison (-1, 0, +1) against other.
func (s SimpleDecimalValue) Cmp(other SimpleDecimalValue) int {
	ac := s.Coeff()
	bc := other.Coeff()
	targetScale := s.scale
	if other.scale > targetScale {
		targetScale = other.scale
	}
	ten := big.NewInt(10)
	if s.scale < targetScale {
		mul := new(big.Int).Exp(ten, big.NewInt(int64(targetScale-s.scale)), nil)
		ac.Mul(ac, mul)
	}
	if other.scale < targetScale {
		mul := new(big.Int).Exp(ten, big.NewInt(int64(targetScale-other.scale)), nil)
		bc.Mul(bc, mul)
	}
	return ac.Cmp(bc)
}

func (s SimpleDecimalValue) String() string {
	if s.coeff == nil || s.coeff.Sign() == 0 {
		return "0"
	}
	neg := s.coeff.Sign() < 0
	abs := new(big.Int).Abs(s.coeff).String()
	if s.scale == 0 {
		if neg {
			return "-" + abs
		}
		return abs
	}
	var out string
	if len(abs) <= s.scale {
		out = "0." + strings.Repeat("0", s.scale-len(abs)) + abs
	} else {
		split := len(abs) - s.scale
		out = abs[:split] + "." + abs[split:]
	}
	if neg {
		return "-" + out
	}
	return out
}

// ExactNumber returns the normalized base-10 string representation.
func (s SimpleDecimalValue) ExactNumber() string {
	return s.String()
}

// MarshalJSON encodes the exact decimal token without routing through float64.
func (s SimpleDecimalValue) MarshalJSON() ([]byte, error) {
	return []byte(s.String()), nil
}

func (s SimpleDecimalValue) Type() Type {
	return Decimal
}

func (s SimpleDecimalValue) Truthy() bool {
	return s.coeff != nil && s.coeff.Sign() != 0
}

func (s SimpleDecimalValue) Elements() int {
	return 1
}

func (s SimpleDecimalValue) Length() int {
	return 1
}

func (s SimpleDecimalValue) Array() []Value {
	return []Value{s}
}

func (s SimpleDecimalValue) Time() *time.Time {
	return nil
}

func (s SimpleDecimalValue) Integer() *int {
	if s.coeff == nil {
		z := 0
		return &z
	}
	q := new(big.Int).Set(s.coeff)
	if s.scale > 0 {
		div := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(s.scale)), nil)
		q.Quo(q, div)
	}
	if !q.IsInt64() {
		return nil
	}
	i64 := q.Int64()
	if i64 < math.MinInt || i64 > math.MaxInt {
		return nil
	}
	iv := int(i64)
	return &iv
}

func (s SimpleDecimalValue) Float64() *float64 {
	f, err := strconv.ParseFloat(s.String(), 64)
	if err != nil {
		return nil
	}
	return &f
}

func (s SimpleDecimalValue) Equal(jv Value) bool {
	if jv == nil {
		return false
	}
	if other, _, _, err := ParseExactNumeric(jv); err == nil {
		return s.Cmp(other) == 0
	}
	return s.String() == jv.String()
}

func (s SimpleDecimalValue) Less(jv Value) bool {
	if jv != nil {
		if other, isBlank, _, err := ParseExactNumeric(jv); err == nil && !isBlank {
			return s.Cmp(other) < 0
		}
	}
	return strings.Compare(s.String(), jv.String()) < 0
}

// ParseDecimalString parses a trimmed finite decimal string (supporting optional sign,
// fractional digits, and base-10 exponent) into a normalized SimpleDecimalValue.
func ParseDecimalString(raw string) (SimpleDecimalValue, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return SimpleDecimalValue{}, fmt.Errorf("%w: empty string", ErrNonNumericValue)
	}
	neg := false
	if s[0] == '+' || s[0] == '-' {
		neg = s[0] == '-'
		s = s[1:]
	}
	if s == "" {
		return SimpleDecimalValue{}, fmt.Errorf("%w: %q", ErrNonNumericValue, raw)
	}

	mantissa := s
	var exp int64
	if idx := strings.IndexAny(s, "eE"); idx >= 0 {
		mantissa = s[:idx]
		expStr := s[idx+1:]
		if mantissa == "" || expStr == "" {
			return SimpleDecimalValue{}, fmt.Errorf("%w: %q", ErrNonNumericValue, raw)
		}
		parsedExp, err := strconv.ParseInt(expStr, 10, 64)
		if err != nil {
			if errors.Is(err, strconv.ErrRange) {
				return SimpleDecimalValue{}, fmt.Errorf("%w: exponent %q in %q", ErrDecimalRangeExceeded, expStr, raw)
			}
			return SimpleDecimalValue{}, fmt.Errorf("%w: %q", ErrNonNumericValue, raw)
		}
		if parsedExp > MaxDecimalExponent || parsedExp < -MaxDecimalExponent {
			return SimpleDecimalValue{}, fmt.Errorf("%w: exponent %d exceeds limit [-%d, %d]", ErrDecimalRangeExceeded, parsedExp, MaxDecimalExponent, MaxDecimalExponent)
		}
		exp = parsedExp
	}

	dotCount := strings.Count(mantissa, ".")
	if dotCount > 1 {
		return SimpleDecimalValue{}, fmt.Errorf("%w: %q", ErrNonNumericValue, raw)
	}
	intPart := mantissa
	fracPart := ""
	if dotCount == 1 {
		dotIdx := strings.IndexByte(mantissa, '.')
		intPart = mantissa[:dotIdx]
		fracPart = mantissa[dotIdx+1:]
	}
	if intPart == "" && fracPart == "" {
		return SimpleDecimalValue{}, fmt.Errorf("%w: %q", ErrNonNumericValue, raw)
	}
	for i := 0; i < len(intPart); i++ {
		if intPart[i] < '0' || intPart[i] > '9' {
			return SimpleDecimalValue{}, fmt.Errorf("%w: %q", ErrNonNumericValue, raw)
		}
	}
	for i := 0; i < len(fracPart); i++ {
		if fracPart[i] < '0' || fracPart[i] > '9' {
			return SimpleDecimalValue{}, fmt.Errorf("%w: %q", ErrNonNumericValue, raw)
		}
	}

	sigInt := strings.TrimLeft(intPart, "0")
	sigFrac := strings.TrimRight(fracPart, "0")
	if sigInt == "" && sigFrac == "" {
		return SimpleDecimalValue{coeff: big.NewInt(0), scale: 0}, nil
	}

	if len(sigFrac) > MaxDecimalScale || len(sigInt)+len(sigFrac) > MaxDecimalDigits {
		return SimpleDecimalValue{}, fmt.Errorf("%w: mantissa precision exceeds limit (%d digits / %d scale)", ErrDecimalRangeExceeded, MaxDecimalDigits, MaxDecimalScale)
	}

	// Safe int64 arithmetic: 0 <= len(sigFrac) <= MaxDecimalScale and |exp| <= MaxDecimalExponent.
	scale64 := int64(len(sigFrac)) - exp
	if scale64 > MaxDecimalScale {
		return SimpleDecimalValue{}, fmt.Errorf("%w: resulting scale %d exceeds max %d", ErrDecimalRangeExceeded, scale64, MaxDecimalScale)
	}
	if scale64 < 0 && int64(len(sigInt)+len(sigFrac))+(-scale64) > MaxDecimalDigits {
		return SimpleDecimalValue{}, fmt.Errorf("%w: resulting integer magnitude exceeds max %d digits", ErrDecimalRangeExceeded, MaxDecimalDigits)
	}

	digits := sigInt + sigFrac
	coeff, ok := new(big.Int).SetString(digits, 10)
	if !ok {
		return SimpleDecimalValue{}, fmt.Errorf("%w: %q", ErrNonNumericValue, raw)
	}
	if neg {
		coeff.Neg(coeff)
	}
	return NewSimpleDecimalValue(coeff, int(scale64)), nil
}

// ParseExactNumeric converts a pimtrace.Value to an exact SimpleDecimalValue.
// Blank/nil values report isBlank = true without error.
// Non-numeric strings and NaN/Inf floats return an actionable error.
func ParseExactNumeric(v Value) (dec SimpleDecimalValue, isBlank bool, hasFraction bool, err error) {
	if v == nil || v.Type() == Nil {
		return SimpleDecimalValue{}, true, false, nil
	}
	switch tv := v.(type) {
	case *SimpleNilValue:
		return SimpleDecimalValue{}, true, false, nil
	case SimpleIntegerValue:
		return NewSimpleDecimalValue(big.NewInt(int64(tv)), 0), false, false, nil
	case SimpleDecimalValue:
		return NewSimpleDecimalValue(tv.coeff, tv.scale), false, tv.scale > 0, nil
	case SimpleFloatValue:
		f := float64(tv)
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return SimpleDecimalValue{}, false, true, fmt.Errorf("%w: %v", ErrNonFiniteNumber, f)
		}
		formatted := strconv.FormatFloat(f, 'g', -1, 64)
		d, err := ParseDecimalString(formatted)
		if err != nil {
			return SimpleDecimalValue{}, false, true, err
		}
		return d, false, d.scale > 0 || strings.ContainsAny(formatted, ".eE"), nil
	default:
		s := strings.TrimSpace(v.String())
		if s == "" {
			return SimpleDecimalValue{}, true, false, nil
		}
		if strings.EqualFold(s, "nan") || strings.EqualFold(s, "inf") || strings.EqualFold(s, "+inf") || strings.EqualFold(s, "-inf") || strings.EqualFold(s, "infinity") || strings.EqualFold(s, "+infinity") || strings.EqualFold(s, "-infinity") {
			return SimpleDecimalValue{}, false, false, fmt.Errorf("%w: %q", ErrNonFiniteNumber, s)
		}
		d, err := ParseDecimalString(s)
		if err != nil {
			return SimpleDecimalValue{}, false, false, err
		}
		return d, false, d.scale > 0 || strings.ContainsAny(s, ".eE"), nil
	}
}
