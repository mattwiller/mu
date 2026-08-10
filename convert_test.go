package mu

import (
	"math"
	"math/big"
	"strings"
	"testing"

	"gotest.tools/v3/assert"
	"gotest.tools/v3/assert/cmp"
)

func TestConvertRatio(t *testing.T) {
	cases := []struct {
		x        float64
		from, to string
		want     float64 // expected result
	}{
		{1, "kg", "[lb_av]", 2.2046226218487757},
		{1, "[lb_av]", "kg", 0.45359237},
		{1, "m", "cm", 100},
		{1, "Ym", "ym", 1e48},
		{1, "J.s", "[h]", 1.5091901796421518e33},
		{1, "10*3", "1", 1000},
		{1, "g", "g", 1},
		{6.3, "s/4/m", "s/m", 1.575},
	}
	for _, c := range cases {
		got, err := Convert(c.x, c.from, c.to)
		if !assert.Check(t, err == nil, "Convert(%v, %q, %q): %v", c.x, c.from, c.to, err) {
			continue
		}
		assert.Check(t, relDiff(got, c.want) <= 1e-12,
			"Convert(%v, %q, %q) = %v, want %v", c.x, c.from, c.to, got, c.want)
	}
}

func TestConvertAffine(t *testing.T) {
	cases := []struct {
		x        float64
		from, to string
		want     float64
	}{
		{0, "Cel", "K", 273.15},
		{100, "Cel", "[degF]", 212},
		{32, "[degF]", "Cel", 0},
		{212, "[degF]", "K", 373.15},
		{0, "[degRe]", "Cel", 0},
		{80, "[degRe]", "Cel", 100},
		{0, "Cel", "[degRe]", 0},
		{1000, "mCel", "Cel", 1},     // prefixed special: 1000 mCel = 1 Cel
		{0, "mCel", "K", 273.15 + 0}, // 0 mCel = (0+273.15) K? no: (1e-3*0 + 273.15) K
		{-273.15, "Cel", "K", 0},
	}
	for _, c := range cases {
		got, err := Convert(c.x, c.from, c.to)
		if !assert.Check(t, err == nil, "Convert(%v, %q, %q): %v", c.x, c.from, c.to, err) {
			continue
		}
		d := relDiff(got, c.want)
		assert.Check(t, d <= 1e-12,
			"Convert(%v, %q, %q) = %v, want %v (rel diff %g)", c.x, c.from, c.to, got, c.want, d)
	}
}

func TestRatDestinationConvention(t *testing.T) {
	// Rat writes into the caller-supplied destination and does not mutate the
	// converter's shared factors.
	cv, err := NewConverter("[lb_av]", "g")
	assert.NilError(t, err)
	a0 := new(big.Rat).Set(cv.aRat)
	z := new(big.Rat)
	for i := 0; i < 3; i++ {
		r, err := cv.Rat(z, big.NewRat(2, 1))
		assert.NilError(t, err, "Rat returned error")
		assert.Assert(t, r == z, "Rat did not return the destination")
		assert.Assert(t, z.Cmp(big.NewRat(45359237, 50000)) == 0, "got %s", z)
	}
	assert.Assert(t, cv.aRat.Cmp(a0) == 0, "converter factor mutated")
}

func TestDomainErrors(t *testing.T) {
	rat, err := ConvertRat(new(big.Rat), big.NewRat(-1, 1), "W", "B[W]")
	assert.Check(t, cmp.ErrorIs(err, ErrRange),
		"expected ConvertRat error, got result %s, %s", rat, err)
	f, err := Convert(-1, "W", "B[W]")
	assert.Check(t, cmp.ErrorIs(err, ErrRange),
		"expected Convert error, got result %f, %s", f, err)
}

// TestFloat64Range covers the non-finite cases in the float64 path: non-finite input, non-finite result (overflow and
// special-function domain errors), and exact conversion coefficients that float64 cannot represent.
func TestFloat64Range(t *testing.T) {
	// Non-finite input is reported as such, not as a result range error.
	for _, x := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
		got, err := Convert(x, "m", "cm")
		assert.Check(t, cmp.ErrorIs(err, ErrRange), "Convert(%v, m, cm): err = %v", x, err)
		assert.Check(t, strings.Contains(err.Error(), "input"),
			"Convert(%v, m, cm): err = %v, want it to name the input", x, err)
		assert.Assert(t, math.IsNaN(got) || math.IsInf(got, 0),
			"Convert(%v, m, cm) = %v, want non-finite", x, got)
	}

	// Non-finite results are errors, not silent values.
	over, err := Convert(1e300, "Ym", "ym") // 1e372, overflows float64
	assert.Check(t, cmp.ErrorIs(err, ErrRange), "overflow: err = %v", err)
	assert.Assert(t, math.IsInf(over, 1), "overflow: got %v, want +Inf", over)

	neg, err := Convert(0, "Pa", "dB[SPL]") // log10(0) = -Inf, a domain error
	assert.Check(t, cmp.ErrorIs(err, ErrRange), "domain error: err = %v", err)
	assert.Assert(t, math.IsInf(neg, -1), "domain error: got %v, want -Inf", neg)

	// Exact coefficients outside float64's range: construction still succeeds
	// (Rat and Coefficients stay usable) but Float64 and Convert report
	// ErrRange.
	for _, pair := range [][2]string{
		{"10*120.10*120.10*120", "1"},  // coefficient overflows to +Inf
		{"/10*120/10*120/10*120", "1"}, // coefficient underflows to 0
		{"1", "10*120.10*120.10*120"},  // reciprocal underflows to 0
	} {
		cv, err := NewConverter(pair[0], pair[1])
		assert.NilError(t, err, "NewConverter(%q, %q)", pair[0], pair[1])

		_, err = cv.Float64(1)
		assert.Check(t, cmp.ErrorIs(err, ErrRange), "%s -> %s: Float64 err = %v", pair[0], pair[1], err)
		_, err = Convert(1, pair[0], pair[1])
		assert.Check(t, cmp.ErrorIs(err, ErrRange), "%s -> %s: Convert err = %v", pair[0], pair[1], err)

		z, err := cv.Rat(new(big.Rat), big.NewRat(1, 1))
		assert.NilError(t, err, "%s -> %s: Rat", pair[0], pair[1])
		assert.Assert(t, z.Sign() > 0, "%s -> %s: Rat = %s", pair[0], pair[1], z)
	}

	// A hoisted converter agrees with Convert on an ordinary conversion.
	cv, err := NewConverter("m", "cm")
	assert.NilError(t, err)
	v1, err1 := cv.Float64(2.5)
	v2, err2 := Convert(2.5, "m", "cm")
	assert.NilError(t, err1)
	assert.NilError(t, err2)
	assert.Equal(t, v1, v2)

	assert.Equal(t, cv.float64Unchecked(2.5), 250.0)
	huge, err := NewConverter("10*120.10*120.10*120", "1")
	assert.NilError(t, err)
	assert.Assert(t, math.IsInf(huge.float64Unchecked(1), 1))
}

// TestRatSpecialRange covers the special-function branch of Converter.Rat: an input magnitude too large for float64
// must error, not silently become ±Inf.
func TestRatSpecialRange(t *testing.T) {
	cv, err := NewConverter("W", "B[W]")
	assert.NilError(t, err)
	big400 := new(big.Rat).SetInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(400), nil))
	rat, err := cv.Rat(new(big.Rat), big400)
	assert.Check(t, cmp.ErrorIs(err, ErrRange),
		"expected ErrRange, got result %v, %v", rat, err)
	assert.Check(t, strings.Contains(err.Error(), "input"),
		"err = %v, want it to name the input", err)
}

func TestEmptyUnitError(t *testing.T) {
	conv, err := NewConverterFromUnits(&Unit{}, &Unit{})
	assert.Assert(t, err != nil, "expected error on empty unit conversion; got %v", conv)
}

func TestCommensurable(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"kg", "[lb_av]", true},
		{"Cel", "[degF]", true},
		{"B[W]", "W", true},
		{"B[W]", "V", false},
		{"B[V]", "B[mV]", true},
		{"[iU]", "mol", false},
		{"[IU]", "[iU]", true},
		{"m", "s", false},
	}
	for _, c := range cases {
		got, err := Commensurable(c.a, c.b)
		if !assert.Check(t, err == nil, "Commensurable(%q, %q): %v", c.a, c.b, err) {
			continue
		}
		assert.Check(t, got == c.want,
			"Commensurable(%q, %q) = %v, want %v", c.a, c.b, got, c.want)
	}
	_, err := Commensurable("zz", "m")
	assert.Check(t, err != nil, "Commensurable with unknown unit: want error")
}

// TestArbitraryUnits covers arbitrary units: self-commensurable only, with [IU] and [iU] collapsing to the same id.
func TestArbitraryUnits(t *testing.T) {
	got, err := Convert(1, "[iU]/mL", "[iU]/L")
	assert.Check(t, err == nil && got == 1000,
		"1 [iU]/mL -> [iU]/L = %v, %v; want 1000", got, err)
	got, err = Convert(1, "[IU]", "[iU]")
	assert.Check(t, err == nil && got == 1,
		"1 [IU] -> [iU] = %v, %v; want 1", got, err)
	got, err = Convert(1000, "m[iU]", "[IU]")
	assert.Check(t, err == nil && got == 1,
		"1000 m[iU] -> [IU] = %v, %v; want 1", got, err)
	for _, pair := range [][2]string{{"[iU]", "mol"}, {"[CFU]", "[PFU]"}} {
		_, err := Convert(1, pair[0], pair[1])
		assert.Check(t, cmp.ErrorIs(err, ErrIncommensurable),
			"%s -> %s = %v, want ErrIncommensurable", pair[0], pair[1], err)
	}
	// [hp_X] (unprimed) is arbitrary while [hp'_X] (primed) is special; they
	// must not be confused.
	_, err = Convert(1, "[hp_X]", "1")
	assert.Check(t, cmp.ErrorIs(err, ErrIncommensurable),
		"[hp_X] -> 1 = %v, want ErrIncommensurable", err)
	got, err = Convert(2, "[hp'_X]", "1")
	assert.Check(t, err == nil && relDiff(got, 0.01) <= 1e-12,
		"2 [hp'_X] -> 1 = %v, %v; want 0.01", got, err)
	_, err = Convert(1, "[hp_X]", "[hp'_X]")
	assert.Check(t, cmp.ErrorIs(err, ErrIncommensurable),
		"[hp_X] -> [hp'_X] = %v, want ErrIncommensurable", err)
	// Arbitrary units cancel: [iU]/[IU] is plain dimensionless.
	got, err = Convert(2, "[iU]/[IU]", "1")
	assert.Check(t, err == nil && got == 2,
		"2 [iU]/[IU] -> 1 = %v, %v; want 2", got, err)
}

func TestIdentityShortCircuit(t *testing.T) {
	got, err := Convert(42, "kg", "kg")
	assert.Check(t, err == nil && got == 42, "Convert(42, kg, kg) = %v, %v", got, err)
	c1, err := NewConverter("kg", "kg")
	assert.NilError(t, err)
	c2, err := NewConverter("m", "m")
	assert.NilError(t, err)
	assert.Check(t, c1 == c2, "identity converters should be shared")
}

// TestNewConverterNamesSide asserts NewConverter wraps parse errors to name the failing side.
func TestNewConverterNamesSide(t *testing.T) {
	_, err := NewConverter("zz-bad-source", "m")
	assert.Check(t, err != nil && strings.Contains(err.Error(), `mu: source unit "zz-bad-source"`),
		"source side error = %v", err)
	_, err = NewConverter("m", "zz-bad-target")
	assert.Check(t, err != nil && strings.Contains(err.Error(), `mu: target unit "zz-bad-target"`),
		"target side error = %v", err)
}
