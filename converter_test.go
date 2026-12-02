package mu

import (
	"math"
	"math/big"
	"testing"

	"gotest.tools/v3/assert"
)

// TestCoefficients covers the linear introspection path: exact rational coefficients for ratio and affine converters,
// ok=false for special ones.
func TestCoefficients(t *testing.T) {
	// Ratio: 1 kg = 100000000/45359237 [lb_av], b = 0.
	c, err := NewConverter("kg", "[lb_av]")
	assert.NilError(t, err)
	a, b, ok := c.Coefficients()
	assert.Assert(t, ok)
	assert.Equal(t, a.Cmp(big.NewRat(100000000, 45359237)), 0, "a = %s", a)
	assert.Equal(t, b.Sign(), 0, "b = %s", b)

	// Affine: x Cel = (9/5)x + 32 [degF], both exact.
	c, err = NewConverter("Cel", "[degF]")
	assert.NilError(t, err)
	a, b, ok = c.Coefficients()
	assert.Assert(t, ok)
	assert.Equal(t, a.Cmp(big.NewRat(9, 5)), 0, "a = %s", a)
	assert.Equal(t, b.Cmp(big.NewRat(32, 1)), 0, "b = %s", b)

	// Special conversions are not linear.
	c, err = NewConverter("dB[SPL]", "Pa")
	assert.NilError(t, err)
	_, _, ok = c.Coefficients()
	assert.Assert(t, !ok, "special conversion reported linear coefficients")
}

// TestAffineFloat64Deterministic pins the bits of an affine conversion: one fused multiply-add, whatever the platform.
// An unfused x*a + b rounds twice and gives -511.98357999999996 for this input.
func TestAffineFloat64Deterministic(t *testing.T) {
	c, err := NewConverter("Cel", "[degF]")
	assert.NilError(t, err)
	got, err := c.Float64(-302.2131)
	assert.NilError(t, err)
	assert.Equal(t, got, -511.98358)
	got, err = c.Float64(100)
	assert.NilError(t, err)
	assert.Equal(t, got, 212.0)
}

// TestCoefficientsExactWhenFloat64Fails proves Coefficients does not surface f64Err: a converter whose float64
// coefficient is unrepresentable still hands out the exact rationals.
func TestCoefficientsExactWhenFloat64Fails(t *testing.T) {
	// Ym -> ym is exactly 1e48: finite but not exactly representable in
	// float64.
	c, err := NewConverter("Ym", "ym")
	assert.NilError(t, err)
	a, _, ok := c.Coefficients()
	assert.Assert(t, ok)
	pow48 := new(big.Int).Exp(big.NewInt(10), big.NewInt(48), nil)
	assert.Equal(t, a.Cmp(new(big.Rat).SetInt(pow48)), 0, "a = %s", a)

	// 1e360 overflows float64 outright: Float64 reports ErrRange, yet
	// Coefficients still returns the exact rational.
	c, err = NewConverter("10*120.10*120.10*120", "1")
	assert.NilError(t, err)
	_, err = c.Float64(1)
	assert.Assert(t, err != nil, "expected Float64 to fail")
	a, _, ok = c.Coefficients()
	assert.Assert(t, ok)
	pow360 := new(big.Int).Exp(big.NewInt(10), big.NewInt(360), nil)
	assert.Equal(t, a.Cmp(new(big.Rat).SetInt(pow360)), 0, "a = %s", a)
}

// TestCoefficientsAreCopies: mutating the returned coefficients must not disturb the shared cached converter.
func TestCoefficientsAreCopies(t *testing.T) {
	c, err := NewConverter("kg", "[lb_av]")
	assert.NilError(t, err)
	a, b, ok := c.Coefficients()
	assert.Assert(t, ok)
	a.SetInt64(0)
	b.SetInt64(7)
	z, err := c.Rat(new(big.Rat), big.NewRat(1, 1))
	assert.NilError(t, err)
	assert.Equal(t, z.Cmp(big.NewRat(100000000, 45359237)), 0, "z = %s", z)
}

// TestSpecialEnds covers the special-conversion introspection path on dB[SPL] -> Pa: a lgTimes2 end with prefix and
// magnitude, against a plain ratio end.
func TestSpecialEnds(t *testing.T) {
	c, err := NewConverter("dB[SPL]", "Pa")
	assert.NilError(t, err)
	from, to, ok := c.SpecialEnds()
	assert.Assert(t, ok)

	// dB[SPL] is lgTimes2 with gamma = 2e-5 Pa = 1/50 in base units (mass is
	// g, so Pa itself canonicalizes with magnitude 1000), and the deci prefix.
	assert.Equal(t, from.Function, "lgTimes2")
	assert.Equal(t, from.Magnitude.Cmp(big.NewRat(1, 50)), 0, "gamma = %s", from.Magnitude)
	assert.Assert(t, from.Prefix != nil, "dB[SPL] carries the deci prefix")
	assert.Equal(t, from.Prefix.Cmp(big.NewRat(1, 10)), 0, "prefix = %s", from.Prefix)
	assert.Assert(t, from.ToCanonical != nil && from.FromCanonical != nil)

	// Pa is a plain ratio end: no function, no prefix.
	assert.Equal(t, to.Function, "")
	assert.Assert(t, to.Prefix == nil)
	assert.Equal(t, to.Magnitude.Cmp(big.NewRat(1000, 1)), 0, "gamma = %s", to.Magnitude)
	assert.Assert(t, to.ToCanonical == nil && to.FromCanonical == nil)

	// The documented mapping reproduces the conversion: 20 dB[SPL] is 2e-4
	// Pa, a canonical magnitude of 0.2 g/m/s2.
	pf, _ := from.Prefix.Float64()
	gf, _ := from.Magnitude.Float64()
	m := from.ToCanonical(20*pf) * gf
	assert.Check(t, relDiff(m, 0.2) <= 1e-12, "canonical magnitude = %v, want 0.2", m)

	// Linear conversions have no special ends.
	c, err = NewConverter("kg", "[lb_av]")
	assert.NilError(t, err)
	_, _, ok = c.SpecialEnds()
	assert.Assert(t, !ok, "ratio conversion reported special ends")

	// The ends round-trip through each other.
	x := from.FromCanonical(m/gf) / pf
	assert.Check(t, math.Abs(x-20) <= 1e-9, "round trip = %v, want 20", x)
}
