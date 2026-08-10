package dec

import (
	"math"
	"math/big"
	"testing"

	"github.com/mattwiller/mu"
	"github.com/shopspring/decimal"
	"gotest.tools/v3/assert"
	"gotest.tools/v3/assert/cmp"
)

func relDiff(got, want float64) float64 {
	if got == want {
		return 0
	}
	if want == 0 {
		return math.Abs(got)
	}
	return math.Abs((got - want) / want)
}

// relDiffRat is relDiff over exact rationals: a relative error between two 34-digit decimals cannot be measured in
// float64, which carries fewer than half that many digits.
func relDiffRat(got, want *big.Rat) *big.Rat {
	d := new(big.Rat).Sub(got, want)
	if want.Sign() == 0 {
		return d.Abs(d)
	}
	return d.Abs(d.Quo(d, want))
}

func TestDecimalConversion(t *testing.T) {
	cv, err := NewConverter("kg", "[lb_av]")
	assert.NilError(t, err)
	got, err := cv.Convert(decimal.New(1, 0))
	assert.NilError(t, err)
	f, _ := got.Float64()
	assert.Check(t, relDiff(f, 2.2046226218487757) <= 1e-18, "got %v", f)
	// Affine: 100 Cel = 212 [degF].
	cv, err = NewConverter("Cel", "[degF]")
	assert.NilError(t, err)
	got, err = cv.Convert(decimal.New(100, 0))
	assert.NilError(t, err)
	assert.Check(t, got.Cmp(decimal.New(212, 0)) == 0,
		"100 Cel -> [degF] = %s, want 212", got)
}

// TestDecimalRange covers conversions whose factor is far outside the range of a fixed-width decimal — Ym->ym is
// exactly 1e48, and [h] is Planck's constant. All three value types must handle them.
func TestDecimalRange(t *testing.T) {
	for _, pair := range [][2]string{{"Ym", "ym"}, {"J.s", "[h]"}, {"[in_i]", "Em"}} {
		uc, err := mu.NewConverter(pair[0], pair[1])
		assert.NilError(t, err, "mu.NewConverter(%q, %q)", pair[0], pair[1])
		got, err := uc.Float64(1)
		assert.NilError(t, err, "%s -> %s: Float64", pair[0], pair[1])
		assert.Check(t, !math.IsNaN(got) && got != 0,
			"%s -> %s: Float64 broken: %v", pair[0], pair[1], got)
		z, err := uc.Rat(new(big.Rat), big.NewRat(1, 1))
		assert.NilError(t, err, "Rat returned error")
		assert.Check(t, z.Sign() > 0, "%s -> %s: Rat broken: %s", pair[0], pair[1], z)

		cv, err := NewConverter(pair[0], pair[1])
		assert.NilError(t, err, "NewConverter(%q, %q)", pair[0], pair[1])
		d, err := cv.Convert(decimal.New(1, 0))
		assert.NilError(t, err, "%s -> %s: Convert", pair[0], pair[1])
		assert.Check(t, d.Sign() > 0, "%s -> %s: Decimal = %s", pair[0], pair[1], d)

		// The decimal result must agree with the exact rational Rat produced. The comparison runs in rationals: a
		// decimal one would have to name a number of decimal places, and at these magnitudes any fixed count either
		// truncates the reference or flushes the error term to zero, so the metric would report agreement it has not
		// measured.
		relErr := relDiffRat(d.Rat(), z)
		assert.Check(t, relErr.Cmp(ratPow10(-30)) < 0,
			"%s -> %s: Decimal %s vs exact %s (rel err %s)", pair[0], pair[1], d, z.FloatString(60), relErr.FloatString(40))

		d2, err := Convert(decimal.New(1, 0), pair[0], pair[1])
		assert.NilError(t, err, "Convert(%s, %s)", pair[0], pair[1])
		assert.Check(t, d2.Equal(d), "Convert disagrees with Converter.Convert")
	}
}

// TestDecimalRangePastFloat64 goes further than TestDecimalRange can: these factors are zero in float64, so the
// float64 assertions there do not apply, but they are exact powers of ten that a decimal must carry in full. The
// magnitude a raised unit reaches is bounded by the root's maxMagnitudeBits, and ym25 -> Ym25 is close to that bound.
//
// The failure this pins is a silent one. A factor rounded to a fixed number of decimal places rather than significant
// digits comes back as an exact zero with a nil error, and a converter whose factor is zero returns zero for every
// input.
func TestDecimalRangePastFloat64(t *testing.T) {
	for _, c := range []struct{ from, to, want string }{
		{"ym21", "Ym21", "1E-1008"},
		{"ym25", "Ym25", "1E-1200"},
		{"Ym21", "ym21", "1E1008"},
	} {
		d, err := Convert(decimal.New(1, 0), c.from, c.to)
		assert.NilError(t, err, "1 %s -> %s", c.from, c.to)
		assert.Check(t, !d.IsZero(), "1 %s -> %s = 0: the factor was flushed rather than carried", c.from, c.to)

		want, err := decimal.NewFromString(c.want)
		assert.NilError(t, err)
		assert.Check(t, d.Equal(want), "1 %s -> %s = %s, want %s", c.from, c.to, d, c.want)
	}
}

// TestDomainErrorsDecimal is the decimal half of the root's TestDomainErrors.
func TestDomainErrorsDecimal(t *testing.T) {
	d, err := Convert(decimal.New(-1, 0), "W", "B[W]")
	assert.Check(t, cmp.ErrorIs(err, mu.ErrRange),
		"expected Convert error, got result %s, %s", d, err)
}

// TestDecimalSpecialFloatFallbackRange covers the decimal->float64 fallback in the tangent/hpQ family: a decimal
// outside float64's range must error rather than silently convert to ±Inf
func TestDecimalSpecialFloatFallback(t *testing.T) {
	cv, err := NewConverter("deg", "%[slope]") // 100tan: float64 fallback only
	assert.NilError(t, err)
	_, err = cv.Convert(decimal.New(1, 100000))
	assert.Check(t, cmp.ErrorIs(err, mu.ErrRange), "expected ErrRange, got %v", err)

	// Underflow to float64 zero is an error too, unless the value is zero.
	cv, err = NewConverter("%[slope]", "deg")
	assert.NilError(t, err)
	_, err = cv.Convert(decimal.New(1, -100000))
	assert.Check(t, cmp.ErrorIs(err, mu.ErrRange), "expected ErrRange, got %v", err)
	zero, err := cv.Convert(decimal.New(0, 0))
	assert.NilError(t, err)
	assert.Assert(t, zero.IsZero())

	for _, x := range []decimal.Decimal{decimal.New(0, 0), decimal.New(-1, 0)} {
		d, err := Convert(x, "1", "[hp'_Q]") // hpQ: float64 fallback only
		assert.Check(t, cmp.ErrorIs(err, mu.ErrRange),
			"%s 1 -> [hp'_Q]: expected ErrRange, got %s, %v", x, d, err)
	}
}

// TestCrossTypeAgreement checks Float64, Rat and Decimal agree within each type's expected precision.
func TestCrossTypeAgreement(t *testing.T) {
	cases := []struct {
		x        float64
		from, to string
	}{
		{1, "kg", "[lb_av]"},
		{37.5, "Cel", "[degF]"},
		{6.3, "[in_i]", "m"},
		{1, "mm[Hg]", "Pa"},
		{1, "4.[pi].10*-7.N/A2", "N/A2"},
	}
	for _, c := range cases {
		uc, err := mu.NewConverter(c.from, c.to)
		if !assert.Check(t, err == nil, "mu.NewConverter(%q, %q): %v", c.from, c.to, err) {
			continue
		}
		f64, err := uc.Float64(c.x)
		assert.NilError(t, err, "%v %s->%s: Float64", c.x, c.from, c.to)
		rat, err := uc.Rat(new(big.Rat), new(big.Rat).SetFloat64(c.x))
		assert.NilError(t, err, "Rat returned error")
		rf, _ := rat.Float64()
		assert.Check(t, relDiff(rf, f64) <= 1e-15,
			"%v %s->%s: Rat %v vs Float64 %v", c.x, c.from, c.to, rf, f64)

		dc, err := NewConverter(c.from, c.to)
		assert.NilError(t, err, "NewConverter(%q, %q)", c.from, c.to)
		dec, err := dc.Convert(decimal.New(int64(c.x*1000), -3))
		if !assert.Check(t, err == nil, "%v %s->%s: Decimal: %v", c.x, c.from, c.to, err) {
			continue
		}
		df, _ := dec.Float64()
		// decimal carries Precision significant digits at any magnitude, so the
		// agreement here is bounded by float64, not by the decimal type.
		assert.Check(t, relDiff(df, f64) <= 1e-15,
			"%v %s->%s: Decimal %v vs Float64 %v", c.x, c.from, c.to, df, f64)
	}
}

// TestFromConverter exercises wrapping an existing *mu.Converter.
func TestFromConverter(t *testing.T) {
	_, err := FromConverter(nil)
	assert.Assert(t, err != nil, "FromConverter(nil) expected error")

	t.Run("ratio", func(t *testing.T) {
		root, err := mu.NewConverter("kg", "[lb_av]")
		assert.NilError(t, err)
		cv, err := FromConverter(root)
		assert.NilError(t, err)
		got, err := cv.Convert(decimal.New(1, 0))
		assert.NilError(t, err)
		f, _ := got.Float64()
		assert.Check(t, relDiff(f, 2.2046226218487757) <= 1e-18, "got %v", f)
	})

	t.Run("affine", func(t *testing.T) {
		root, err := mu.NewConverter("Cel", "[degF]")
		assert.NilError(t, err)
		cv, err := FromConverter(root)
		assert.NilError(t, err)
		got, err := cv.Convert(decimal.New(100, 0))
		assert.NilError(t, err)
		assert.Check(t, got.Cmp(decimal.New(212, 0)) == 0, "got %s", got)
	})

	t.Run("special", func(t *testing.T) {
		root, err := mu.NewConverter("B[W]", "W")
		assert.NilError(t, err)
		cv, err := FromConverter(root)
		assert.NilError(t, err)
		got, err := cv.Convert(decimal.New(2, 0))
		assert.NilError(t, err)
		assert.Check(t, got.Cmp(decimal.New(100, 0)) == 0, "got %s", got)
	})

	t.Run("wide factor", func(t *testing.T) {
		root, err := mu.NewConverter("Ym", "ym")
		assert.NilError(t, err)
		cv, err := FromConverter(root)
		assert.NilError(t, err)
		got, err := cv.Convert(decimal.New(1, 0))
		assert.NilError(t, err)
		assert.Check(t, got.Cmp(decimal.New(1, 48)) == 0, "got %s", got)
	})

	t.Run("case insensitive root", func(t *testing.T) {
		root, err := mu.CaseInsensitive.NewConverter("KG", "[LB_AV]")
		assert.NilError(t, err)
		cv, err := FromConverter(root)
		assert.NilError(t, err)
		got, err := cv.Convert(decimal.New(1, 0))
		assert.NilError(t, err)
		f, _ := got.Float64()
		assert.Check(t, relDiff(f, 2.2046226218487757) <= 1e-18, "got %v", f)
	})
}
