package apd

import (
	"math"

	"github.com/cockroachdb/apd/v3"
	"github.com/mattwiller/mu"
)

// Converter converts decimal values between two commensurable units. It is derived from a root *mu.Converter's exact
// rational core, built once, and safe to share across goroutines: instances come out of the package cache and must
// never be mutated.
type Converter struct {
	aDec, bDec *apd.Decimal // linear: y = x*a + b
	hasB       bool         // false: y = x*a (bDec is zero)
	spec       *specialConv // nil unless the conversion is special
}

// wrapConverter derives the decimal coefficients eagerly: an apd.Converter is only ever built by a caller that wants
// decimals, so there is no lazy path.
func wrapConverter(c *mu.Converter) *Converter {
	if a, b, ok := c.Coefficients(); ok {
		return &Converter{aDec: ratToDecimal(a), bDec: ratToDecimal(b), hasB: b.Sign() != 0}
	}
	from, to, _ := c.SpecialEnds()
	return &Converter{spec: &specialConv{from: newSide(from), to: newSide(to)}}
}

// Convert converts d from the source to the target unit, rounded to Precision significant digits. d is not mutated; the
// result is a fresh decimal. Ratio and affine conversions cannot fail. A conversion through a transcendental special
// unit returns an error wrapping mu.ErrRange when the value falls outside the function's domain.
func (c *Converter) Convert(d *apd.Decimal) (*apd.Decimal, error) {
	if c.spec != nil {
		m, err := c.spec.from.toCanonicalDec(d)
		if err != nil {
			return nil, err
		}
		out, err := c.spec.to.fromCanonicalDec(m)
		if err != nil {
			return nil, err
		}
		r := new(apd.Decimal)
		_, err = ctxFinal.Round(r, out)
		return r, err
	}
	r := new(apd.Decimal)
	if _, err := ctxExact.Mul(r, d, c.aDec); err != nil {
		return nil, err
	}
	if c.hasB {
		if _, err := ctxExact.Add(r, r, c.bDec); err != nil {
			return nil, err
		}
	}
	_, err := ctxFinal.Round(r, r)
	return r, err
}

// specialConv is a conversion through a transcendental special unit, compiled to its two ends.
type specialConv struct {
	from, to specialSide
}

// specialSide is one end of a special conversion: the decimal magnitude and prefix, the root's float64 closures, and
// the decimal-native function pair when the UCUM function name has one (see apdFuncs).
type specialSide struct {
	fn           *apdFunc // decimal-native pair, nil when the name has none
	toF64        func(float64) float64
	fromF64      func(float64) float64
	magDec, pDec *apd.Decimal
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
	if f, ok := apdFuncs[e.Function]; ok {
		s.fn = &f
	}
	return s
}

// toCanonicalDec maps a value in this side's unit to its canonical magnitude.
func (s *specialSide) toCanonicalDec(d *apd.Decimal) (*apd.Decimal, error) {
	m := new(apd.Decimal)
	if s.toF64 == nil {
		_, err := ctxGuard.Mul(m, d, s.magDec)
		return m, err
	}
	v := d
	if s.hasP {
		v = new(apd.Decimal)
		if _, err := ctxGuard.Mul(v, d, s.pDec); err != nil {
			return nil, err
		}
	}
	tv, err := s.applyTo(v)
	if err != nil {
		return nil, err
	}
	_, err = ctxGuard.Mul(m, tv, s.magDec)
	return m, err
}

// fromCanonicalDec maps a canonical magnitude to a value in this side's unit. The divisions run at guard precision so
// that the final rounding in Convert, not an intermediate quotient, is what sets the result's accuracy.
func (s *specialSide) fromCanonicalDec(m *apd.Decimal) (*apd.Decimal, error) {
	q := new(apd.Decimal)
	if _, err := ctxGuard.Quo(q, m, s.magDec); err != nil {
		return nil, err
	}
	if s.fromF64 == nil {
		return q, nil
	}
	y, err := s.applyFrom(q)
	if err != nil || !s.hasP {
		return y, err
	}
	r := new(apd.Decimal)
	_, err = ctxGuard.Quo(r, y, s.pDec)
	return r, err
}

// applyTo applies the forward function natively where possible, falling back through float64 otherwise. Domain failures
// come back from the library as trapped conditions, so they are wrapped to keep errors.Is(err, mu.ErrRange) true.
func (s *specialSide) applyTo(v *apd.Decimal) (*apd.Decimal, error) {
	if s.fn != nil {
		return checkedResult(s.fn.toApd(v))
	}
	f, err := v.Float64()
	if err != nil || math.IsInf(f, 0) || (!v.IsZero() && f == 0) {
		return nil, &wrapError{"mu: value outside representable range: value not representable as float64", mu.ErrRange}
	}
	return checkedResult(new(apd.Decimal).SetFloat64(s.toF64(f)))
}

// applyFrom applies the inverse function natively where possible, falling back through float64 otherwise.
func (s *specialSide) applyFrom(m *apd.Decimal) (*apd.Decimal, error) {
	if s.fn != nil {
		return checkedResult(s.fn.fromApd(m))
	}
	f, err := m.Float64()
	if err != nil || math.IsInf(f, 0) || (!m.IsZero() && f == 0) {
		return nil, &wrapError{"mu: value outside representable range: value not representable as float64", mu.ErrRange}
	}
	return checkedResult(new(apd.Decimal).SetFloat64(s.fromF64(f)))
}

func checkedResult(d *apd.Decimal, err error) (*apd.Decimal, error) {
	if err != nil {
		return nil, &wrapError{"mu: value outside representable range: " + err.Error(), mu.ErrRange}
	}
	if d.Form != apd.Finite {
		return nil, &wrapError{"mu: value outside representable range: result out of range", mu.ErrRange}
	}
	return d, nil
}
