package govalues

import (
	"errors"
	"math"
	"math/big"
	"strconv"

	"github.com/govalues/decimal"
	"github.com/mattwiller/mu"
)

// Converter converts decimal values between two commensurable units. It is derived from a root *mu.Converter's exact
// rational core, built once, and safe to share across goroutines: instances come out of the package cache and must
// never be mutated.
type Converter struct {
	aDec, bDec decimal.Decimal // linear: y = x*a + b
	hasB       bool            // false: y = x*a (bDec is zero)
	coeffErr   error           // a coefficient outside decimal's range
	spec       *specialConv    // nil unless the conversion is special
}

// wrapConverter derives the decimal coefficients eagerly. A coefficient range failure is retained for Convert, just
// as the root retains a float64 coefficient failure on an otherwise valid converter.
func wrapConverter(c *mu.Converter) *Converter {
	if a, b, ok := c.Coefficients(); ok {
		aDec, aErr := ratToDecimal(a, "conversion coefficient")
		bDec, bErr := ratToDecimal(b, "conversion coefficient")
		if aErr == nil {
			aErr = bErr
		}
		return &Converter{aDec: aDec, bDec: bDec, hasB: b.Sign() != 0, coeffErr: aErr}
	}
	from, to, _ := c.SpecialEnds()
	s := &specialConv{from: newSide(from), to: newSide(to), magRat: new(big.Rat).Quo(from.Magnitude, to.Magnitude)}
	s.fallback = s.from.isFallback() || s.to.isFallback()
	s.retry = s.from.isWide() || s.to.isWide()
	if !s.fallback {
		s.magDec, s.err = ratToDecimal(s.magRat, "conversion coefficient")
	}
	return &Converter{spec: s}
}

// Convert converts d from the source to the target unit, rounded to at most Precision significant digits. Arithmetic
// and transcendental domain failures return an error wrapping mu.ErrRange. A nonzero result never silently becomes zero.
func (c *Converter) Convert(d decimal.Decimal) (decimal.Decimal, error) {
	if c.coeffErr != nil {
		return decimal.Decimal{}, c.coeffErr
	}
	if c.spec != nil {
		return c.spec.convert(d)
	}
	if c.hasB {
		return checkedFMA(d, c.aDec, c.bDec)
	}
	return checkedMul(d, c.aDec)
}

// checkedMul multiplies two decimals and rejects a nonzero product rounded to zero.
func checkedMul(a, b decimal.Decimal) (decimal.Decimal, error) {
	d, err := a.Mul(b)
	if err != nil {
		return decimal.Decimal{}, rangeError(err)
	}
	if d.IsZero() && !a.IsZero() && !b.IsZero() {
		return decimal.Decimal{}, rangeError(errUnderflow)
	}
	return d, nil
}

// checkedQuo divides two decimals and rejects a nonzero quotient rounded to zero.
func checkedQuo(a, b decimal.Decimal) (decimal.Decimal, error) {
	d, err := a.Quo(b)
	if err != nil {
		return decimal.Decimal{}, rangeError(err)
	}
	if d.IsZero() && !a.IsZero() {
		return decimal.Decimal{}, rangeError(errUnderflow)
	}
	return d, nil
}

// checkedFMA evaluates d*a+b without intermediate rounding. Zero is valid only when the fixed-width operands cancel
// exactly; otherwise it is an underflow. The exact check allocates, but runs only on a zero result.
func checkedFMA(d, a, b decimal.Decimal) (decimal.Decimal, error) {
	out, err := b.AddMul(d, a)
	if err != nil {
		return decimal.Decimal{}, rangeError(err)
	}
	if !out.IsZero() || exactLinearZero(d, a, b) {
		return out, nil
	}
	return decimal.Decimal{}, rangeError(errUnderflow)
}

func exactLinearZero(d, a, b decimal.Decimal) bool {
	x := decToRat(d)
	return x.Mul(x, decToRat(a)).Add(x, decToRat(b)).Sign() == 0
}

// decToRat converts a decimal to an exact rational.
func decToRat(d decimal.Decimal) *big.Rat {
	num := new(big.Int).SetUint64(d.Coef())
	if d.IsNeg() {
		num.Neg(num)
	}
	return new(big.Rat).SetFrac(num, pow10(d.Scale()))
}

// specialConv is a conversion through a transcendental special unit, compiled to its two ends. magRat is the ratio of
// their magnitudes; using the ratio avoids overflowing on a large canonical magnitude that cancels between the ends.
// magDec is its decimal form, used only when neither end falls back to float64.
type specialConv struct {
	from, to specialSide
	magRat   *big.Rat
	magDec   decimal.Decimal
	fallback bool // an end evaluates its function through the root's float64 closures
	retry    bool // an end's native function is wide: when the decimal evaluation fails, retry through float64
	err      error
}

// specialSide is one end of a special conversion: the prefix, the root's float64 closures, and the decimal-native
// function pair when the UCUM function name has one.
type specialSide struct {
	fn      *govaluesFunc
	toF64   func(float64) float64
	fromF64 func(float64) float64
	pRat    *big.Rat // nil when the end has no prefix
	pDec    decimal.Decimal
	err     error
}

// newSide compiles one introspected end. A function with no decimal-native pair keeps the root's float64 closures.
func newSide(e mu.SpecialEnd) specialSide {
	s := specialSide{toF64: e.ToCanonical, fromF64: e.FromCanonical, pRat: e.Prefix}
	if e.Prefix != nil {
		s.pDec, s.err = ratToDecimal(e.Prefix, "conversion coefficient")
	}
	if f, ok := govaluesFuncs[e.Function]; ok {
		s.fn = &f
	}
	return s
}

// isFallback reports whether the end's function has no decimal-native pair.
func (s *specialSide) isFallback() bool {
	return s.fn == nil && s.toF64 != nil
}

// isWide reports whether the end's native function can leave decimal's range even when the conversion's result fits.
func (s *specialSide) isWide() bool {
	return s.fn != nil && s.fn.wide
}

// ratFn is the decimal-native pair usable on the exact-rational path. A wide function is excluded there: its decimal
// result need not fit, so the end uses the root's float64 closures instead.
func (s *specialSide) ratFn() *govaluesFunc {
	if s.fn != nil && !s.fn.wide {
		return s.fn
	}
	return nil
}

// convert evaluates in decimal when every end has a native function. A wide function leaves decimal's range on
// conversions such as B[W] to TW, whose canonical value 1E20 W cancels against the magnitude ratio; a failed decimal
// evaluation is therefore retried on the exact-rational path, where only the result must fit.
func (s *specialConv) convert(d decimal.Decimal) (decimal.Decimal, error) {
	if s.fallback {
		return s.convertFallback(d)
	}
	out, err := s.convertNative(d)
	if err != nil && s.retry {
		return s.convertFallback(d)
	}
	return out, err
}

// convertNative composes the ends directly: fFrom(d*pFrom) * (magFrom/magTo), then the inverse target function and
// prefix.
func (s *specialConv) convertNative(d decimal.Decimal) (decimal.Decimal, error) {
	if s.err != nil {
		return decimal.Decimal{}, s.err
	}
	if s.from.err != nil {
		return decimal.Decimal{}, s.from.err
	}
	if s.to.err != nil {
		return decimal.Decimal{}, s.to.err
	}
	v := d
	var err error
	if s.from.pRat != nil {
		v, err = checkedMul(v, s.from.pDec)
		if err != nil {
			return decimal.Decimal{}, err
		}
	}
	if s.from.fn != nil {
		v, err = s.from.fn.toDec(v)
		if err != nil {
			return decimal.Decimal{}, err
		}
	}
	v, err = checkedMul(v, s.magDec)
	if err != nil {
		return decimal.Decimal{}, err
	}
	if s.to.fn != nil {
		v, err = s.to.fn.fromDec(v)
		if err != nil {
			return decimal.Decimal{}, err
		}
	}
	if s.to.pRat != nil {
		return checkedQuo(v, s.to.pDec)
	}
	return v, nil
}

// convertFallback evaluates a conversion with a float64-only end. Values between the ends stay exact rationals, so
// only the result must fit decimal's range: in 20 B[W] -> TW the canonical 1E20 W is out of range on its own, but
// cancels against the magnitude ratio. Float64 results enter through their shortest decimal representation, as
// decimal.NewFromFloat64 reads them, so 10^-7 is 0.0000001 rather than its binary approximation.
func (s *specialConv) convertFallback(d decimal.Decimal) (decimal.Decimal, error) {
	m, err := s.from.toRat(decToRat(d))
	if err != nil {
		return decimal.Decimal{}, err
	}
	y, err := s.to.fromRat(m.Mul(m, s.magRat))
	if err != nil {
		return decimal.Decimal{}, err
	}
	return ratToDecimal(y, "result")
}

// toRat maps x, in this end's unit, through the prefix and forward function. x may be overwritten.
func (s *specialSide) toRat(x *big.Rat) (*big.Rat, error) {
	if s.pRat != nil {
		x.Mul(x, s.pRat)
	}
	if fn := s.ratFn(); fn != nil {
		return viaDecimal(x, fn.toDec)
	}
	if s.toF64 == nil {
		return x, nil
	}
	f, _, err := ratFloat64(x)
	if err != nil {
		return nil, err
	}
	r := s.toF64(f)
	// The forward functions (exponentials and atan) are zero at most at zero, so any other zero is underflow.
	if r == 0 && x.Sign() != 0 {
		return nil, rangeError(errUnderflow)
	}
	return floatToRat(r)
}

// fromRat maps a canonical value m through the inverse function and divides out the prefix. m may be overwritten.
func (s *specialSide) fromRat(m *big.Rat) (*big.Rat, error) {
	var err error
	switch {
	case s.ratFn() != nil:
		m, err = viaDecimal(m, s.fn.fromDec)
	case s.fromF64 != nil:
		var f float64
		var exact bool
		f, exact, err = ratFloat64(m)
		if err != nil {
			return nil, err
		}
		r := s.fromF64(f)
		// The inverse functions (logarithms and tan) are zero at a single exact argument. Zero from a rounded argument
		// is a nonzero result lost: ln(1.000000000000000001) rounds its argument to 1.
		if r == 0 && !exact {
			return nil, rangeError(errUnderflow)
		}
		m, err = floatToRat(r)
	}
	if err != nil {
		return nil, err
	}
	if s.pRat != nil {
		m.Quo(m, s.pRat)
	}
	return m, nil
}

// viaDecimal applies a decimal-native function to an exact intermediate on the fallback path.
func viaDecimal(x *big.Rat, f func(decimal.Decimal) (decimal.Decimal, error)) (*big.Rat, error) {
	v, err := ratToDecimal(x, "value")
	if err != nil {
		return nil, err
	}
	v, err = f(v)
	if err != nil {
		return nil, err
	}
	return decToRat(v), nil
}

// ratFloat64 rounds a fallback argument to float64, rejecting values outside float64's range.
func ratFloat64(x *big.Rat) (f float64, exact bool, err error) {
	f, exact = x.Float64()
	if math.IsInf(f, 0) || (f == 0 && x.Sign() != 0) {
		return 0, false, rangeError(errors.New("value not representable as float64"))
	}
	return f, exact, nil
}

// floatToRat converts a fallback result through its shortest decimal representation, rejecting non-finite values.
func floatToRat(f float64) (*big.Rat, error) {
	if math.IsInf(f, 0) || math.IsNaN(f) {
		return nil, rangeError(errors.New("result out of range"))
	}
	r, _ := new(big.Rat).SetString(strconv.FormatFloat(f, 'g', -1, 64))
	return r, nil
}
