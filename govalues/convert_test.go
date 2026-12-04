package govalues

import (
	"math"
	"testing"

	"github.com/govalues/decimal"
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
	got, err := Convert(decimal.One, "kg", "[lb_av]")
	assert.NilError(t, err)
	assert.Equal(t, got.String(), "2.204622621848775807")

	// Exact coefficients carry no padding zeros into results.
	got, err = Convert(decimal.MustNew(5, 0), "m", "cm")
	assert.NilError(t, err)
	assert.Equal(t, got.String(), "500")
	got, err = Convert(decimal.One, "kg", "g")
	assert.NilError(t, err)
	assert.Equal(t, got.String(), "1000")

	got, err = Convert(decimal.Hundred, "Cel", "[degF]")
	assert.NilError(t, err)
	assert.Equal(t, got.Cmp(decimal.MustNew(212, 0)), 0, "100 Cel -> [degF] = %s, want 212", got)

	got, err = Convert(decimal.MustParse("-273.15"), "Cel", "K")
	assert.NilError(t, err)
	assert.Assert(t, got.IsZero(), "exact affine cancellation must not be reported as underflow")

	got, err = CaseInsensitive.Convert(decimal.Hundred, "CEL", "[DEGF]")
	assert.NilError(t, err)
	assert.Equal(t, got.Cmp(decimal.MustNew(212, 0)), 0)
}

func TestDecimalCoefficientRange(t *testing.T) {
	for _, pair := range [][2]string{
		{"Ym", "ym"},     // 1E48
		{"J.s", "[h]"},   // about 1.5E33
		{"[h]", "J.s"},   // about 6.6E-34
		{"[in_i]", "Em"}, // 2.54E-20 rounds to zero at scale 19
		{"ym21", "Ym21"}, // 1E-1008
		{"Ym21", "ym21"}, // 1E1008
		{"u", "kg"},      // about 1.7E-27
		{"kg", "u"},      // about 6E26
	} {
		cv, err := NewConverter(pair[0], pair[1])
		assert.NilError(t, err, "NewConverter(%q, %q)", pair[0], pair[1])
		d, err := cv.Convert(decimal.One)
		assert.Check(t, cmp.ErrorIs(err, mu.ErrRange),
			"1 %s -> %s: expected ErrRange, got %s, %v", pair[0], pair[1], d, err)
	}
}

func TestDecimalResultRange(t *testing.T) {
	_, err := Convert(decimal.MustParse("100000000000000000"), "km", "m")
	assert.Check(t, cmp.ErrorIs(err, mu.ErrRange), "expected overflow, got %v", err)

	_, err = Convert(decimal.MustParse("0.0000000000000000001"), "m", "km")
	assert.Check(t, cmp.ErrorIs(err, mu.ErrRange), "expected underflow, got %v", err)

	got, err := Convert(decimal.Zero, "m", "km")
	assert.NilError(t, err)
	assert.Assert(t, got.IsZero())
}

func TestAffineUnderflow(t *testing.T) {
	// d*a+b is exactly 1E-38. FMA returns zero because that is below scale 19; it is not an exact cancellation.
	d := decimal.MustParse("1.000000000000000001")
	a := decimal.MustParse("0.0000000000000000001")
	b := a.Neg()
	out, err := checkedFMA(d, a, b)
	assert.Check(t, cmp.ErrorIs(err, mu.ErrRange), "got %s, %v", out, err)
}

func TestDomainErrorsDecimal(t *testing.T) {
	d, err := Convert(decimal.NegOne, "W", "B[W]")
	assert.Check(t, cmp.ErrorIs(err, mu.ErrRange), "expected ErrRange, got %s, %v", d, err)
}

func TestCrossTypeAgreement(t *testing.T) {
	for _, c := range []struct {
		x        float64
		from, to string
	}{
		{1, "kg", "[lb_av]"},
		{37.5, "Cel", "[degF]"},
		{6.3, "[in_i]", "m"},
		{1, "mm[Hg]", "Pa"},
		{1, "4.[pi].10*-7.N/A2", "N/A2"},
	} {
		f64, err := mu.Convert(c.x, c.from, c.to)
		assert.NilError(t, err)
		x, err := decimal.NewFromFloat64(c.x)
		assert.NilError(t, err)
		d, err := Convert(x, c.from, c.to)
		assert.NilError(t, err)
		df, ok := d.Float64()
		assert.Assert(t, ok)
		assert.Check(t, relDiff(df, f64) <= 1e-12,
			"%v %s->%s: Decimal %v vs Float64 %v", c.x, c.from, c.to, df, f64)
	}
}

func TestFromConverter(t *testing.T) {
	_, err := FromConverter(nil)
	assert.Assert(t, err != nil)

	t.Run("ratio", func(t *testing.T) {
		root, err := mu.NewConverter("kg", "[lb_av]")
		assert.NilError(t, err)
		cv, err := FromConverter(root)
		assert.NilError(t, err)
		got, err := cv.Convert(decimal.One)
		assert.NilError(t, err)
		assert.Equal(t, got.String(), "2.204622621848775807")
	})

	t.Run("special", func(t *testing.T) {
		root, err := mu.NewConverter("B[W]", "W")
		assert.NilError(t, err)
		cv, err := FromConverter(root)
		assert.NilError(t, err)
		got, err := cv.Convert(decimal.Two)
		assert.NilError(t, err)
		assert.Equal(t, got.Cmp(decimal.Hundred), 0)
	})

	t.Run("wide factor", func(t *testing.T) {
		root, err := mu.NewConverter("Ym", "ym")
		assert.NilError(t, err)
		cv, err := FromConverter(root)
		assert.NilError(t, err)
		_, err = cv.Convert(decimal.One)
		assert.Check(t, cmp.ErrorIs(err, mu.ErrRange))
	})

	t.Run("case insensitive root", func(t *testing.T) {
		root, err := mu.CaseInsensitive.NewConverter("KG", "[LB_AV]")
		assert.NilError(t, err)
		cv, err := FromConverter(root)
		assert.NilError(t, err)
		got, err := cv.Convert(decimal.One)
		assert.NilError(t, err)
		assert.Equal(t, got.String(), "2.204622621848775807")
	})
}
