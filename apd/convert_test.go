package apd

import (
	"math"
	"math/big"
	"testing"

	"github.com/cockroachdb/apd/v3"
	"github.com/mattwiller/mu"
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

func TestDecimalConversion(t *testing.T) {
	cv, err := NewConverter("kg", "[lb_av]")
	assert.NilError(t, err)
	got, err := cv.Convert(apd.New(1, 0))
	assert.NilError(t, err)
	f, err := got.Float64()
	assert.NilError(t, err)
	assert.Check(t, relDiff(f, 2.2046226218487757) <= 1e-18, "got %v", f)
	// Affine: 100 Cel = 212 [degF].
	cv, err = NewConverter("Cel", "[degF]")
	assert.NilError(t, err)
	got, err = cv.Convert(apd.New(100, 0))
	assert.NilError(t, err)
	assert.Check(t, got.Cmp(apd.New(212, 0)) == 0,
		"100 Cel -> [degF] = %s, want 212", got)
}

// TestDecimalRange covers conversions whose factor is far outside the range of a fixed-width decimal — Ym->ym is
// exactly 1e48, and [h] is Planck's constant. All three value types must handle them.
func TestDecimalRange(t *testing.T) {
	// Wide enough to hold the exact rational for the relative-error check.
	ctxWide := apd.BaseContext.WithPrecision(60)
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
		d, err := cv.Convert(apd.New(1, 0))
		assert.NilError(t, err, "%s -> %s: Convert", pair[0], pair[1])
		assert.Check(t, d.Sign() > 0, "%s -> %s: Decimal = %s", pair[0], pair[1], d)

		// The decimal result must agree with the exact rational Rat produced.
		num, denom := new(apd.Decimal), new(apd.Decimal)
		num.Coeff.SetMathBigInt(z.Num())
		denom.Coeff.SetMathBigInt(z.Denom())
		want := new(apd.Decimal)
		_, err = ctxWide.Quo(want, num, denom)
		assert.NilError(t, err)
		relErr := new(apd.Decimal)
		_, err = ctxWide.Sub(relErr, d, want)
		assert.NilError(t, err)
		_, err = ctxWide.Quo(relErr, relErr.Abs(relErr), want)
		assert.NilError(t, err)
		assert.Check(t, relErr.Cmp(apd.New(1, -30)) < 0,
			"%s -> %s: Decimal %s vs exact %s (rel err %s)", pair[0], pair[1], d, want, relErr)

		d2, err := Convert(apd.New(1, 0), pair[0], pair[1])
		assert.NilError(t, err, "Convert(%s, %s)", pair[0], pair[1])
		assert.Check(t, d2.Cmp(d) == 0, "Convert disagrees with Converter.Convert")
	}
}

// TestDecimalRangePastFloat64 is the apd half of dec's test of the same name: factors that are zero in float64 but
// exact powers of ten a decimal must carry in full. It is the reference the dec side is held to, so it has to make the
// claim on its own rather than inherit it.
func TestDecimalRangePastFloat64(t *testing.T) {
	for _, c := range []struct{ from, to, want string }{
		{"ym21", "Ym21", "1E-1008"},
		{"ym25", "Ym25", "1E-1200"},
		{"Ym21", "ym21", "1E1008"},
	} {
		d, err := Convert(apd.New(1, 0), c.from, c.to)
		assert.NilError(t, err, "1 %s -> %s", c.from, c.to)
		assert.Check(t, !d.IsZero(), "1 %s -> %s = 0: the factor was flushed rather than carried", c.from, c.to)

		want, _, err := apd.NewFromString(c.want)
		assert.NilError(t, err)
		assert.Check(t, d.Cmp(want) == 0, "1 %s -> %s = %s, want %s", c.from, c.to, d, c.want)
	}
}

// TestDomainErrorsDecimal is the decimal half of the root's TestDomainErrors.
func TestDomainErrorsDecimal(t *testing.T) {
	d, err := Convert(apd.New(-1, 0), "W", "B[W]")
	assert.Check(t, cmp.ErrorIs(err, mu.ErrRange),
		"expected Convert error, got result %v, %v", d, err)
}

// TestDecimalSpecialFloatFallbackRange covers the decimal->float64 fallback in the tangent/hpQ family: a decimal
// outside float64's range must error rather than silently convert ±Inf.
func TestDecimalSpecialFloatFallbackRange(t *testing.T) {
	cv, err := NewConverter("deg", "%[slope]") // 100tan: float64 fallback only
	assert.NilError(t, err)
	_, err = cv.Convert(apd.New(1, 400))
	assert.Check(t, cmp.ErrorIs(err, mu.ErrRange), "expected ErrRange, got %v", err)

	// Underflow to float64 zero is an error too, unless the value is zero.
	cv, err = NewConverter("%[slope]", "deg")
	assert.NilError(t, err)
	_, err = cv.Convert(apd.New(1, -400))
	assert.Check(t, cmp.ErrorIs(err, mu.ErrRange), "expected ErrRange, got %v", err)
	zero, err := cv.Convert(apd.New(0, 0))
	assert.NilError(t, err)
	assert.Assert(t, zero.IsZero())
}

func TestDecimalSpecialNonFinite(t *testing.T) {
	for _, c := range []struct{ from, to string }{
		{"1", "B"},        // lg: native Log10(0) == -Inf
		{"1", "Np"},       // ln: native Ln(0) == -Inf
		{"1", "bit_s"},    // ld: native Ln(0) == -Inf
		{"mol/l", "[pH]"}, // pH: native, negated
		{"1", "[hp'_X]"},
		{"1", "[hp'_Q]"}, // hpQ: float64 fallback, -log_50000(0) == +Inf
	} {
		d, err := Convert(apd.New(0, 0), c.from, c.to)
		assert.Check(t, cmp.ErrorIs(err, mu.ErrRange),
			"0 %s -> %s: expected ErrRange, got %v, %v", c.from, c.to, d, err)
	}
	// The float64 fallback outside its domain: -log_50000(-1) == NaN
	d, err := Convert(apd.New(-1, 0), "1", "[hp'_Q]")
	assert.Check(t, cmp.ErrorIs(err, mu.ErrRange),
		"-1 1 -> [hp'_Q]: expected ErrRange, got %v, %v", d, err)
}

// TestSpecialExtremeMagnitudes is the regression guard for the magnitudes that motivate a decimal backend: the
// homeopathic potencies are labelled at dilutions float64 cannot carry, and every quotient and transcendental
// evaluation on the way must be taken at significant-digit precision rather than to a fixed number of decimal places.
// The sibling dec package has the same table in mu's e2e_test.go.
func TestSpecialExtremeMagnitudes(t *testing.T) {
	for _, c := range []struct{ from, to, x, want string }{
		{"1", "[hp'_C]", "1E-60", "30"},   // 30C, a potency sold off the shelf
		{"[hp'_C]", "1", "30", "1E-60"},   //
		{"1", "[hp'_X]", "1E-100", "100"}, // 100X
		{"[hp'_X]", "1", "100", "1E-100"}, //
		{"1", "[hp'_M]", "1E-300", "100"}, // 100M
		{"[hp'_M]", "1", "100", "1E-300"}, //
		{"mol/l", "[pH]", "1E-45", "45"},
		{"[pH]", "mol/l", "45", "1E-45"},
		{"1", "B", "1E-100", "-100"},
		{"B", "1", "-100", "1E-100"},
		// 2^-200 written out in full: the shortest float64 form of it is a different number, whose base-2 logarithm is
		// not an integer.
		{"1", "bit_s", "6.2230152778611417071440640537801242405902521687211671331011166147896988340353834E-61", "-200"},
		{"bit_s", "1", "-8", "0.00390625"},
		{"W", "B[W]", "1E-60", "-60"},
		{"B[W]", "W", "-57", "1E-57"},
	} {
		t.Run(c.x+" "+c.from+" -> "+c.to, func(t *testing.T) {
			x, _, err := new(apd.Decimal).SetString(c.x)
			assert.NilError(t, err)
			want, _, err := new(apd.Decimal).SetString(c.want)
			assert.NilError(t, err)

			got, err := Convert(x, c.from, c.to)
			assert.NilError(t, err, "%s %s -> %s", c.x, c.from, c.to)
			assert.Check(t, got.Cmp(want) == 0,
				"%s %s -> %s = %s, want exactly %s", c.x, c.from, c.to, got, want)
		})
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
		dec, err := dc.Convert(apd.New(int64(c.x*1000), -3))
		if !assert.Check(t, err == nil, "%v %s->%s: Decimal: %v", c.x, c.from, c.to, err) {
			continue
		}
		df, err := dec.Float64()
		assert.NilError(t, err)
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
		got, err := cv.Convert(apd.New(1, 0))
		assert.NilError(t, err)
		f, err := got.Float64()
		assert.NilError(t, err)
		assert.Check(t, relDiff(f, 2.2046226218487757) <= 1e-18, "got %v", f)
	})

	t.Run("affine", func(t *testing.T) {
		root, err := mu.NewConverter("Cel", "[degF]")
		assert.NilError(t, err)
		cv, err := FromConverter(root)
		assert.NilError(t, err)
		got, err := cv.Convert(apd.New(100, 0))
		assert.NilError(t, err)
		assert.Check(t, got.Cmp(apd.New(212, 0)) == 0, "got %s", got)
	})

	t.Run("special", func(t *testing.T) {
		root, err := mu.NewConverter("B[W]", "W")
		assert.NilError(t, err)
		cv, err := FromConverter(root)
		assert.NilError(t, err)
		got, err := cv.Convert(apd.New(2, 0))
		assert.NilError(t, err)
		assert.Check(t, got.Cmp(apd.New(100, 0)) == 0, "got %s", got)
	})

	t.Run("wide factor", func(t *testing.T) {
		root, err := mu.NewConverter("Ym", "ym")
		assert.NilError(t, err)
		cv, err := FromConverter(root)
		assert.NilError(t, err)
		got, err := cv.Convert(apd.New(1, 0))
		assert.NilError(t, err)
		assert.Check(t, got.Cmp(apd.New(1, 48)) == 0, "got %s", got)
	})

	t.Run("case insensitive root", func(t *testing.T) {
		root, err := mu.CaseInsensitive.NewConverter("KG", "[LB_AV]")
		assert.NilError(t, err)
		cv, err := FromConverter(root)
		assert.NilError(t, err)
		got, err := cv.Convert(apd.New(1, 0))
		assert.NilError(t, err)
		f, err := got.Float64()
		assert.NilError(t, err)
		assert.Check(t, relDiff(f, 2.2046226218487757) <= 1e-18, "got %v", f)
	})
}
