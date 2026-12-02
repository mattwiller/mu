package mu

import (
	"errors"
	"math"
	"math/big"
)

// convKind selects the evaluation strategy of a Converter.
type convKind uint8

const (
	kindRatio   convKind = iota // y = x*a
	kindAffine                  // y = x*a + b (temperature scales)
	kindSpecial                 // at least one side is transcendental
)

// Converter converts values between two commensurable units. Instances come from the package cache, are immutable, and
// are safe to share across goroutines. Ratio and affine factors are exact rationals; transcendental special functions
// are evaluated in `float64`.
//
// Coefficients and SpecialEnds expose that rational core as an extension point for other numeric backends:
// [github.com/mattwiller/mu/dec] and [github.com/mattwiller/mu/apd] are built on them.
type Converter struct {
	kind convKind

	// ratio/affine coefficients: y = x*a + b
	aF64, bF64 float64
	f64Err     error    // non-nil when the float64 coefficients are not representable
	aRat, bRat *big.Rat // exact; never mutated by any method

	// spec holds the two compiled ends of a kindSpecial conversion
	spec *specialConv
}

// specialConv is a kindSpecial conversion compiled to its two ends.
type specialConv struct {
	from, to specialSide
}

func compileSpecial(from, to canonical) (*specialConv, error) {
	conv := &specialConv{
		from: specialSide{fn: from.sp, magRat: from.mag, pRat: from.spP, pF64: 1},
		to:   specialSide{fn: to.sp, magRat: to.mag, pRat: to.spP, pF64: 1},
	}

	var fromOK, toOK bool
	conv.from.magF64, fromOK = f64Coeff(from.mag.rat)
	conv.to.magF64, toOK = f64Coeff(to.mag.rat)
	if from.spP != nil {
		var ok bool
		conv.from.pF64, ok = f64Coeff(from.spP)
		fromOK = fromOK && ok
	}
	if to.spP != nil {
		var ok bool
		conv.to.pF64, ok = f64Coeff(to.spP)
		toOK = toOK && ok
	}
	if !fromOK || !toOK {
		// magF64/pF64 are divisors in fromCanonicalF64: zero or infinite
		// coefficients would produce ±Inf from in-domain inputs.
		return conv, &wrapError{"mu: value outside representable range: conversion coefficient is not representable as float64", ErrRange}
	}

	return conv, nil
}

// f64Coeff converts an exact rational coefficient to float64, reporting whether the result is usable: a nonzero
// rational that overflows to ±Inf or underflows to zero reports false.
func f64Coeff(r *big.Rat) (float64, bool) {
	f, _ := r.Float64()
	if math.IsInf(f, 0) || (r.Sign() != 0 && f == 0) {
		return f, false
	}
	return f, true
}

// specialSide is one end of a kindSpecial conversion, compiled from canonical form. A value x in that unit has
// canonical magnitude fn.toF64(x*p)*mag, or x*mag when fn is nil (a plain ratio unit into a special one).
type specialSide struct {
	fn           *specialFunc
	magRat       rat
	pRat         *big.Rat // nil when the unit carries no prefix
	magF64, pF64 float64
}

// newConverter builds a converter between two parsed units, checking commensurability: equal dimensions and equal
// arbitrary-unit terms. For special units the dimension compared is gamma's, so B[W] -> W passes, but not B[W] -> V
func newConverter(from, to *Unit) (*Converter, error) {
	if from == nil || to == nil {
		return nil, errors.New("mu: nil unit")
	}
	if !from.can.commensurable(to.can) || from.can.mag.rat == nil || to.can.mag.rat == nil {
		return nil, &wrapError{"mu: cannot convert " + from.String() + " to " + to.String() + ": " + ErrIncommensurable.Error(), ErrIncommensurable}
	}
	c := &Converter{}

	if from.can.sp == nil && to.can.sp == nil {
		c.kind = kindRatio
		// aRat/bRat may share a magnitude pointer with the parsed units
		// (rat arithmetic shares rather than copies on a 1 operand);
		// safe because Converter methods never mutate them
		c.aRat = from.can.mag.quo(to.can.mag).rat
		c.bRat = new(big.Rat)
	} else if affineSide(from.can) && affineSide(to.can) {
		c.kind = kindAffine
		// An affine special with prefix p, offset beta and defining
		// magnitude gamma contributes canonical = (p*x + beta)*gamma.
		// Composing source and destination gives a = p1*g1/(p2*g2) and b = (b1*g1/g2 - b2)/p2, all exact
		p1, b1, g1 := affineParams(from.can)
		p2, b2, g2 := affineParams(to.can)
		c.aRat = p1.mul(g1).quo(p2.mul(g2)).rat
		t := b1.mul(g1).quo(g2).sub(b2)
		c.bRat = t.quo(p2).rat
	} else {
		c.kind = kindSpecial
		s, err := compileSpecial(from.can, to.can)
		c.spec = s
		if err != nil {
			c.f64Err = err
		}
		return c, nil
	}

	var aOk, bOk bool
	c.aF64, aOk = f64Coeff(c.aRat)
	c.bF64, bOk = f64Coeff(c.bRat)
	if !aOk || !bOk {
		c.f64Err = &wrapError{"mu: value outside representable range: conversion coefficient is not representable as float64", ErrRange}
	}

	return c, nil
}

// affineSide reports whether c can take part in an affine conversion: either a plain ratio unit or an affine special
// (Cel, [degF], [degRe]).
func affineSide(c canonical) bool {
	return c.sp == nil || c.sp.beta != nil
}

// affineParams returns (p, beta, gamma) for an affine-capable side.
func affineParams(c canonical) (p, beta, gamma rat) {
	if c.sp == nil {
		return ratOne, rat{new(big.Rat)}, c.mag
	}
	p = ratOne
	if c.spP != nil {
		p = rat{c.spP}
	}
	return p, rat{c.sp.beta}, c.mag
}

// Coefficients returns the exact coefficients of the linear conversion y = a*x + b, as fresh copies the caller may
// retain and mutate. ok is false for a conversion through a transcendental special unit; see [Converter.SpecialEnds].
//
// ok is true even when the float64 coefficients are not representable (see [Converter.Float64]):
// the rational core is still exact.
func (c *Converter) Coefficients() (a, b *big.Rat, ok bool) {
	if c.kind == kindSpecial {
		return nil, nil, false
	}
	return new(big.Rat).Set(c.aRat), new(big.Rat).Set(c.bRat), true
}

// SpecialEnds describes the two ends of a conversion through a transcendental special unit. ok is false for a linear
// conversion; see [Converter.Coefficients].
func (c *Converter) SpecialEnds() (from, to SpecialEnd, ok bool) {
	if c.kind != kindSpecial {
		return SpecialEnd{}, SpecialEnd{}, false
	}
	return c.spec.from.end(), c.spec.to.end(), true
}

// SpecialEnd is one end of a special conversion. A value x in this end's unit has canonical magnitude
// ToCanonical(x*Prefix)*Magnitude; the inverse is FromCanonical(m/Magnitude)/Prefix. Function is the UCUM function name
// (UnitInfo.Definition.Function), empty for a plain ratio end, where ToCanonical and FromCanonical are nil and the
// mapping is x*Magnitude.
type SpecialEnd struct {
	Function      string
	Magnitude     *big.Rat // scale factor applied outside the special function; never nil
	Prefix        *big.Rat // nil when the unit carries no prefix
	ToCanonical   func(float64) float64
	FromCanonical func(float64) float64
}

// end exposes the compiled side through the public introspection API. The rationals are copies: they may share pointers
// with the parsed units (see newConverter), so handing them out un-copied would let a caller mutate a cached converter.
func (s *specialSide) end() SpecialEnd {
	e := SpecialEnd{Magnitude: new(big.Rat).Set(s.magRat.rat)}
	if s.pRat != nil {
		e.Prefix = new(big.Rat).Set(s.pRat)
	}
	if s.fn != nil {
		e.Function = s.fn.name
		e.ToCanonical = s.fn.toF64
		e.FromCanonical = s.fn.fromF64
	}
	return e
}

// Float64 converts x from the source to the target unit. It returns an error wrapping [ErrRange] when x or the result is
// not finite, or when the conversion coefficients overflow or underflow float64.  Such a converter is still usable via
// [Converter.Rat]. Affine conversions (temperature scales) are evaluated with a single fused multiply-add, so results
// are bit-identical on every platform.
func (c *Converter) Float64(x float64) (float64, error) {
	if c.f64Err != nil {
		return 0, c.f64Err
	}
	if !isFinite(x) {
		return x, &wrapError{"mu: value outside representable range: input value is not finite", ErrRange}
	}
	y := c.float64Unchecked(x)
	if !isFinite(y) {
		return y, &wrapError{"mu: value outside representable range: result out of range", ErrRange}
	}
	return y, nil
}

func isFinite(x float64) bool {
	return math.Abs(x) <= math.MaxFloat64
}

func (c *Converter) float64Unchecked(x float64) float64 {
	switch c.kind {
	case kindRatio:
		return x * c.aF64
	case kindAffine:
		return math.FMA(x, c.aF64, c.bF64)
	default:
		return c.specialF64(x)
	}
}

// Rat converts x, writing the result into z (the math/big destination-argument convention). Ratio and affine
// conversions are exact; transcendental special functions are evaluated in float64 and the result is that float64's
// exact rational form.
func (c *Converter) Rat(z, x *big.Rat) (*big.Rat, error) {
	switch c.kind {
	case kindRatio:
		return z.Mul(x, c.aRat), nil
	case kindAffine:
		z.Mul(x, c.aRat)
		return z.Add(z, c.bRat), nil
	default:
		xf, _ := x.Float64()
		if math.IsInf(xf, 0) {
			return nil, &wrapError{"mu: value outside representable range: input magnitude not representable as float64", ErrRange}
		}
		r := z.SetFloat64(c.specialF64(xf))
		if r == nil {
			return nil, &wrapError{"mu: value outside representable range: result out of range", ErrRange}
		}
		return r, nil
	}
}

// specialF64 evaluates a conversion involving at least one transcendental special unit: source value -> canonical
// magnitude -> target value.
func (c *Converter) specialF64(x float64) float64 {
	return c.spec.to.fromCanonicalF64(c.spec.from.toCanonicalF64(x))
}

// toCanonicalF64 maps a value in this side's unit to its canonical magnitude.
func (s *specialSide) toCanonicalF64(x float64) float64 {
	if s.fn == nil {
		return x * s.magF64
	}
	return s.fn.toF64(x*s.pF64) * s.magF64
}

// fromCanonicalF64 maps a canonical magnitude to a value in this side's unit.
func (s *specialSide) fromCanonicalF64(m float64) float64 {
	if s.fn == nil {
		return m / s.magF64
	}
	return s.fn.fromF64(m/s.magF64) / s.pF64
}

// identityConverter handles every from == to pair with a 1:1 ratio.
var identityConverter = &Converter{
	kind: kindRatio,
	aF64: 1,
	aRat: big.NewRat(1, 1),
	bRat: new(big.Rat),
}
