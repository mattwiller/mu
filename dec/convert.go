package dec

import (
	"math"
	"math/big"

	"github.com/mattwiller/mu"
	"github.com/shopspring/decimal"
)

// Converter converts decimal values between two commensurable units. It is derived from a root *mu.Converter's exact
// rational core, built once, and safe to share across goroutines: instances come out of the package cache and must
// never be mutated.
type Converter struct {
	aDec, bDec decimal.Decimal // linear: y = x*a + b
	hasB       bool            // false: y = x*a (bDec is zero)
	spec       *specialConv    // nil unless the conversion is special
}

// wrapConverter derives the decimal coefficients eagerly: a dec.Converter is only ever built by a caller that wants
// decimals, so there is no lazy path.
func wrapConverter(c *mu.Converter) *Converter {
	if a, b, ok := c.Coefficients(); ok {
		return &Converter{aDec: ratToDecimal(a), bDec: ratToDecimal(b), hasB: b.Sign() != 0}
	}
	from, to, _ := c.SpecialEnds()
	return &Converter{spec: &specialConv{from: newSide(from), to: newSide(to)}}
}

// Convert converts d from the source to the target unit, rounded to Precision significant digits. Ratio and affine
// conversions cannot fail: their factor derives from an exact rational and is carried to whatever depth its magnitude
// needs. A conversion through a transcendental special unit returns an error wrapping mu.ErrRange when the value falls
// outside the function's domain, or when the result falls below the working range Precision documents.
func (c *Converter) Convert(d decimal.Decimal) (decimal.Decimal, error) {
	if c.spec != nil {
		m, err := c.spec.from.toCanonicalDec(d)
		if err != nil {
			return decimal.Decimal{}, err
		}
		out, err := c.spec.to.fromCanonicalDec(m)
		if err != nil {
			return decimal.Decimal{}, err
		}
		return roundSig(out, Precision), nil
	}
	if !c.hasB {
		return roundSig(d.Mul(c.aDec), Precision), nil
	}
	return roundSig(d.Mul(c.aDec).Add(c.bDec), Precision), nil
}

// ratToDecimal converts an exact rational to a decimal.Decimal, correctly rounded to Precision significant digits.
// sigPlacesAt floors the places count at zero, so an integral factor keeps all its digits instead of being rounded
// down — large exact factors such as Avogadro's number stay exact.
//
// The count is uncapped, and nothing here can fail. The root bounds a canonical magnitude at maxMagnitudeBits, so the
// ratio of two of them bottoms out near 1E-1234 and asks for at most ~1270 places, which NewFromBigRat supplies for
// nothing. Capping it instead would flush an exact factor to zero with a nil error — ym21 to Ym21 is exactly 1E-1008 —
// and a conversion whose factor is zero is not a conversion.
func ratToDecimal(r *big.Rat) decimal.Decimal {
	if r.Sign() == 0 {
		return decimal.Decimal{}
	}
	return decimal.NewFromBigRat(r, sigPlacesAt(ratExp10(r), Precision))
}

// specialConv is a conversion through a transcendental special unit, compiled to its two ends.
type specialConv struct {
	from, to specialSide
}

// specialSide is one end of a special conversion: the decimal magnitude and prefix, the root's float64 closures, and
// the decimal-native function pair when the UCUM function name has one (see decFuncs).
type specialSide struct {
	fn           *decFunc // decimal-native pair, nil when the name has none
	toF64        func(float64) float64
	fromF64      func(float64) float64
	magDec, pDec decimal.Decimal
	hasP         bool
}

// newSide compiles one introspected end: the rationals become decimal constants, and the function name selects a
// decimal-native pair where one exists. A name with no entry keeps toF64/fromF64 and evaluates through the float64
// fallback, exactly as the root does.
func newSide(e mu.SpecialEnd) specialSide {
	s := specialSide{
		toF64:   e.ToCanonical,
		fromF64: e.FromCanonical,
		magDec:  ratToDecimal(e.Magnitude),
	}
	if e.Prefix != nil {
		s.pDec = ratToDecimal(e.Prefix)
		s.hasP = true
	}
	if f, ok := decFuncs[e.Function]; ok {
		s.fn = &f
	}
	return s
}

// toCanonicalDec maps a value in this side's unit to its canonical magnitude.
func (s *specialSide) toCanonicalDec(d decimal.Decimal) (decimal.Decimal, error) {
	if s.toF64 == nil {
		return d.Mul(s.magDec), nil
	}
	v := d
	if s.hasP {
		v = d.Mul(s.pDec)
	}
	tv, err := s.applyTo(v)
	if err != nil {
		return decimal.Decimal{}, err
	}
	return tv.Mul(s.magDec), nil
}

// fromCanonicalDec maps a canonical magnitude to a value in this side's unit. The divisions carry a few significant
// digits past Precision so that the final rounding in Convert, not an intermediate quotient, is what sets the result's
// accuracy — at any magnitude, which is why they go through sigDiv rather than DivRound.
func (s *specialSide) fromCanonicalDec(m decimal.Decimal) (decimal.Decimal, error) {
	q, err := sigDiv(m, s.magDec, Precision+4)
	if err != nil || s.fromF64 == nil {
		return q, err
	}
	y, err := s.applyFrom(q)
	if err != nil || !s.hasP {
		return y, err
	}
	return sigDiv(y, s.pDec, Precision+4)
}

// applyTo applies the forward function natively where possible, falling back through float64 otherwise. Domain failures
// come back from the library as bare errors, so they are wrapped to keep errors.Is(err, mu.ErrRange) true.
func (s *specialSide) applyTo(v decimal.Decimal) (decimal.Decimal, error) {
	if s.fn != nil {
		d, err := s.fn.toDec(v)
		if err != nil {
			return decimal.Decimal{}, &wrapError{"mu: value outside representable range: " + err.Error(), mu.ErrRange}
		}
		return d, nil
	}
	f, _ := v.Float64()
	if math.IsInf(f, 0) || (!v.IsZero() && f == 0) {
		return decimal.Decimal{}, &wrapError{"mu: value outside representable range: value not representable as float64", mu.ErrRange}
	}
	return checkedResult(s.toF64(f))
}

// applyFrom applies the inverse function natively where possible, falling back through float64 otherwise.
func (s *specialSide) applyFrom(m decimal.Decimal) (decimal.Decimal, error) {
	if s.fn != nil {
		d, err := s.fn.fromDec(m)
		if err != nil {
			return decimal.Decimal{}, &wrapError{"mu: value outside representable range: " + err.Error(), mu.ErrRange}
		}
		return d, nil
	}
	f, _ := m.Float64()
	if math.IsInf(f, 0) || (!m.IsZero() && f == 0) {
		return decimal.Decimal{}, &wrapError{"mu: value outside representable range: value not representable as float64", mu.ErrRange}
	}
	return checkedResult(s.fromF64(f))
}

func checkedResult(f float64) (decimal.Decimal, error) {
	if math.IsInf(f, 0) || math.IsNaN(f) {
		return decimal.Decimal{}, &wrapError{"mu: value outside representable range: result out of range", mu.ErrRange}
	}
	return decimal.NewFromFloat(f), nil
}
