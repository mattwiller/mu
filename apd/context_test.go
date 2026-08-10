package apd

import (
	"math/big"
	"testing"

	"github.com/cockroachdb/apd/v3"
	"gotest.tools/v3/assert"
)

// The final Round must bound the significant-digit count at any magnitude, including values whose digits all sit left
// of the point.
func TestRoundSig(t *testing.T) {
	for _, s := range []string{
		"1.234567890123456789012345678901234567890123",
		"123456789012345678901234567890123456789012345678",
		"0.000000000000000000000001234567890123456789012345678901234567890",
		"-9.876543210987654321098765432109876543210987",
	} {
		d, _, err := apd.NewFromString(s)
		assert.NilError(t, err)
		got := new(apd.Decimal)
		_, err = ctxFinal.Round(got, d)
		assert.NilError(t, err)
		assert.Check(t, got.NumDigits() <= int64(Precision),
			"Round(%s) = %s has %d significant digits, want <= %d",
			s, got, got.NumDigits(), Precision)
	}
	got := new(apd.Decimal)
	_, err := ctxFinal.Round(got, new(apd.Decimal))
	assert.NilError(t, err)
	assert.Check(t, got.IsZero(), "zero must round to zero")
}

// ratToDecimal keeps an integral factor exact rather than rounding it to Precision digits, which matters for large
// exact constants
func TestRatToDecimalKeepsIntegersExact(t *testing.T) {
	r, ok := new(big.Rat).SetString("602214076000000000000000")
	assert.Assert(t, ok)
	assert.Equal(t, ratToDecimal(r).Text('f'), "602214076000000000000000")
}

// apdRat is an apd result as an exact rational. Text('f') never uses an exponent, so the string always parses.
func apdRat(t *testing.T, d *apd.Decimal) *big.Rat {
	t.Helper()
	r, ok := new(big.Rat).SetString(d.Text('f'))
	assert.Assert(t, ok, "apd result %s is not a decimal number", d)
	return r
}

// sigDigits counts the digits d actually carries. Reduce strips the trailing zeros a rounded coefficient is padded
// with, so a result that kept 18 digits stops presenting as 34 — which is how a backend loses precision without the
// digit count showing it.
func sigDigits(d *apd.Decimal) int64 {
	r := new(apd.Decimal)
	r.Reduce(d)
	if r.IsZero() {
		return 0
	}
	return r.NumDigits()
}

// apd is the reference the dec backend is measured against, so its own accuracy at extreme magnitudes has to be
// asserted here rather than inherited from that comparison. apd.Context.Precision is already a significant-digit
// count, which is why this needs none of the place-count machinery dec carries — but that is a claim, and this is
// where it is checked.
func TestPrecisionHoldsAtAnyMagnitude(t *testing.T) {
	// 1/7 does not terminate in base ten, so every digit is meaningful at every magnitude
	seven := big.NewInt(7)
	for e := -1200; e <= 1200; e += 60 {
		pow := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(abs64(e))), nil)
		r := new(big.Rat).SetFrac(big.NewInt(1), seven)
		if e >= 0 {
			r.Mul(r, new(big.Rat).SetInt(pow))
		} else {
			r.Quo(r, new(big.Rat).SetInt(pow))
		}

		d := ratToDecimal(r)
		assert.Check(t, sigDigits(d) >= int64(Precision)-1,
			"ratToDecimal(1/7 * 1E%d) = %s carries %d digits, want %d", e, d, sigDigits(d), Precision)

		rel := new(big.Rat).Quo(new(big.Rat).Sub(apdRat(t, d), r), r)
		assert.Check(t, rel.Abs(rel).Cmp(new(big.Rat).SetFrac(big.NewInt(1), new(big.Int).Exp(
			big.NewInt(10), big.NewInt(int64(Precision)-2), nil))) <= 0,
			"ratToDecimal(1/7 * 1E%d) = %s, rel err %s", e, d, rel.FloatString(int(Precision)+4))
	}

	// and end to end, through the transcendental path, at magnitudes float64 cannot hold at either end. Every case
	// here has an irrational result, so all 34 digits are meaningful — 1E-1200 1 -> B is exactly -1200 and would
	// assert nothing.
	for _, c := range []struct{ x, from, to string }{
		{"300.5", "[pH]", "mol/l"},
		{"-600.5", "B", "1"},
		{"-1000.5", "B", "1"},
		{"7E-1200", "1", "B"},
		{"1E-600", "1", "bit_s"},
	} {
		x, _, err := apd.NewFromString(c.x)
		assert.NilError(t, err)
		got, err := Convert(x, c.from, c.to)
		assert.NilError(t, err, "%s %s -> %s", c.x, c.from, c.to)
		assert.Check(t, sigDigits(got) >= int64(Precision)-1,
			"%s %s -> %s = %s carries %d digits, want %d", c.x, c.from, c.to, got, sigDigits(got), Precision)
	}
}

func abs64(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

func TestDecimalExtremeFactors(t *testing.T) {
	for _, c := range []struct{ from, to, want string }{
		{"[h]", "J.s", "0.000000000000000000000000000000000662607015"},
		{"[k]", "J/K", "0.00000000000000000000001380649"},
		{"u", "kg", "0.0000000000000000000000000016605390666"},
		{"[m_e]", "kg", "0.00000000000000000000000000000091093837139"},
		{"[c]", "m/s", "299792458"},
		{"eV", "J", "0.0000000000000000001602176634"},
		{"pm", "Gm", "0.000000000000000000001"},
	} {
		got, err := Convert(apd.New(1, 0), c.from, c.to)
		assert.NilError(t, err, "%s -> %s", c.from, c.to)
		assert.Equal(t, got.Text('f'), c.want, "1 %s -> %s", c.from, c.to)
	}
}
