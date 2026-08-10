package dec

import (
	"errors"
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mattwiller/mu"
	"github.com/shopspring/decimal"
	"gotest.tools/v3/assert"
)

func TestRatExp10(t *testing.T) {
	for _, c := range []struct {
		rat  string
		want int
	}{
		{"1", 0}, {"9", 0}, {"10", 1}, {"99", 1}, {"100", 2}, {"1000", 3},
		{"1/3", -1}, {"1/10", -1}, {"1/11", -2}, {"1/100", -2}, {"1/1000", -3},
		{"11/10", 0}, {"10/11", -1}, {"999/1000", -1},
		{"-5", 0}, {"-1/3", -1}, {"-1000", 3},
	} {
		r, ok := new(big.Rat).SetString(c.rat)
		assert.Assert(t, ok, "bad test input %q", c.rat)
		assert.Equal(t, ratExp10(r), c.want, "ratExp10(%s)", c.rat)
	}
}

func TestRatExp10Powers(t *testing.T) {
	for e := -40; e <= 40; e++ {
		p := ratPow10(e)
		assert.Equal(t, ratExp10(p), e, "ratExp10(10^%d)", e)

		just := new(big.Rat).Mul(p, big.NewRat(999999, 1000000))
		assert.Equal(t, ratExp10(just), e-1, "ratExp10(just under 10^%d)", e)
	}
}

func ratPow10(e int) *big.Rat {
	pow := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(abs(e))), nil)
	if e >= 0 {
		return new(big.Rat).SetInt(pow)
	}
	return new(big.Rat).SetFrac(big.NewInt(1), pow)
}

// roundSig must bound the significant-digit count at any magnitude, including values whose digits all sit left of the
// point
func TestRoundSig(t *testing.T) {
	for _, s := range []string{
		"1.234567890123456789012345678901234567890123",
		"123456789012345678901234567890123456789012345678",
		"0.000000000000000000000001234567890123456789012345678901234567890",
		"-9.876543210987654321098765432109876543210987",
	} {
		d, err := decimal.NewFromString(s)
		assert.NilError(t, err)
		got := roundSig(d, Precision)
		assert.Check(t, int32(got.NumDigits()) <= Precision,
			"roundSig(%s) = %s has %d significant digits, want <= %d",
			s, got, got.NumDigits(), Precision)
	}
	assert.Check(t, roundSig(decimal.Decimal{}, Precision).IsZero(), "zero must round to zero")
}

// The sig* helpers exist so that accuracy is set by the caller's final rounding, never by an intermediate. Each test
// below drives its helper across the magnitudes a special-unit conversion actually reaches and asserts the result
// still carries the digits that were asked for; the shopspring method underneath each one, called directly with the
// same number as a place count, fails these at the small end.

const testSig = Precision + 4

// decPow10 is 10^e as a decimal.
func decPow10(e int) decimal.Decimal { return decimal.New(1, int32(e)) }

// assertClose asserts that got agrees with a reference value to sig-1 significant digits. Counting the digits got
// prints would not do the job: rounding to a place count pads the coefficient with trailing zeros, so a result that
// kept 18 digits still presents as 38 — and conversely a fully accurate result whose true expansion has a run of
// zeros in it counts short. The relative error against a much deeper computation is what "kept sig digits" means. The
// one digit of slack covers the reference's own rounding.
func assertClose(t *testing.T, got decimal.Decimal, want *big.Rat, sig int32, format string, args ...any) {
	t.Helper()
	e := relDiffRat(got.Rat(), want)
	assert.Check(t, e.Cmp(ratPow10(1-int(sig))) <= 0, "%s = %s, want %s (rel err %s, tolerance 1E-%d)",
		fmt.Sprintf(format, args...), got, want.FloatString(int(sig)+4), e.FloatString(int(sig)+4), sig-1)
}

// deepPlaces is a place count far past anything the helpers derive, for computing a reference value of the magnitude d
// turned out to have. It floors at testSig+40 places for the same reason sigPow does: a decimal method handed few
// places computes its own guard digits from them, so a reference for a large value has to ask for places it does not
// literally need.
func deepPlaces(d decimal.Decimal) int32 {
	if d.IsZero() {
		return testSig + 40
	}
	return max(testSig+40, sigPlacesAt(decExp10(d), testSig+40))
}

func TestSigDivKeepsSignificantDigits(t *testing.T) {
	// 1/7 does not terminate in base ten, so every digit of the quotient is meaningful at every magnitude
	seven := decimal.NewFromInt(7)
	for e := -300; e <= 300; e += 20 {
		for _, c := range []struct{ a, b decimal.Decimal }{
			{decPow10(e), seven},                            // magnitude on the numerator
			{decimal.NewFromInt(1), seven.Mul(decPow10(e))}, // and on the divisor
		} {
			q, err := sigDiv(c.a, c.b, testSig)
			assert.NilError(t, err, "sigDiv(%s, %s)", c.a, c.b)
			// the reference here is exact: a quotient of rationals
			assertClose(t, q, new(big.Rat).Quo(c.a.Rat(), c.b.Rat()), testSig, "sigDiv(%s, %s)", c.a, c.b)
		}
	}
	z, err := sigDiv(decimal.Decimal{}, seven, testSig)
	assert.NilError(t, err)
	assert.Check(t, z.IsZero(), "zero numerator")

	// A quotient far below the transcendental range is still an ordinary number here: the value range is what bounds
	// a division, and it is deep enough that no conversion reaches it.
	q, err := sigDiv(decPow10(-1200), decOne, testSig)
	assert.NilError(t, err, "sigDiv(1E-1200, 1)")
	assertClose(t, q, ratPow10(-1200), testSig, "sigDiv(1E-1200, 1)")
}

func TestSigPowKeepsSignificantDigits(t *testing.T) {
	for e := -300; e <= 300; e += 20 {
		// a half-integer exponent, so the result is an irrational multiple of a power of ten rather than a bare one
		exp := decimal.New(int64(e)*10+5, -1)
		p, err := sigPow(decTen, exp, testSig)
		assert.NilError(t, err)
		want, err := decTen.PowWithPrecision(exp, deepPlaces(p))
		assert.NilError(t, err)
		assertClose(t, p, want.Rat(), testSig, "sigPow(10, %s)", exp)
	}
	// an exact power of ten must stay exact rather than picking up a rounding tail
	p, err := sigPow(decimal.NewFromInt(100), decimal.NewFromInt(-30), testSig)
	assert.NilError(t, err)
	assert.Equal(t, p.Cmp(decPow10(-60)), 0, "sigPow(100, -30) = %s, want exactly 1E-60", p)
}

func TestSigExpKeepsSignificantDigits(t *testing.T) {
	// exp(v) spans 1E-300 to 1E+300 as v runs over +-690
	for v := -690; v <= 690; v += 30 {
		arg := decimal.NewFromInt(int64(v)).Add(decHalf)
		d, err := sigExp(arg, testSig)
		assert.NilError(t, err)
		want, err := arg.ExpTaylor(deepPlaces(d))
		assert.NilError(t, err)
		assertClose(t, d, want.Rat(), testSig, "sigExp(%s)", arg)
	}
}

// Away from 1, ln is of order 1 to 3 whatever its argument's magnitude, so a fixed place count is already enough
// there; this pins that routing through the helper does not lose that
func TestSigLnKeepsSignificantDigits(t *testing.T) {
	for e := -300; e <= 300; e += 20 {
		arg := decPow10(e).Mul(decimal.NewFromInt(7))
		l, err := sigLn(arg, testSig)
		assert.NilError(t, err)
		want, err := arg.Ln(testSig + 40)
		assert.NilError(t, err)
		assertClose(t, l, want.Rat(), testSig, "sigLn(%s)", arg)
	}
}

// Near 1 the result's magnitude follows d-1 rather than d: ln(1 + 1E-30) is ~1E-30, and a place count fixed at testSig
// would leave it with the four digits that happen to fit above the count
func TestSigLnNearOne(t *testing.T) {
	for e := -1; e >= -100; e-- {
		d := decimal.NewFromInt(1).Add(decPow10(e))
		l, err := sigLn(d, testSig)
		assert.NilError(t, err)
		assert.Check(t, l.Sign() > 0, "sigLn(1 + 1E%d) = %s, want positive", e, l)

		want, err := d.Ln(sigPlacesAt(e, testSig+40))
		assert.NilError(t, err)
		assertClose(t, l, want.Rat(), testSig, "sigLn(1 + 1E%d)", e)
	}
	l, err := sigLn(decimal.NewFromInt(1), testSig)
	assert.NilError(t, err)
	assert.Check(t, l.IsZero(), "sigLn(1) = %s, want zero", l)
}

// A result past the bottom of the working range has to be recognized from the estimate alone, before the place count
// is derived from it: sigPlacesAt turns exactly those estimates into its largest count, so evaluating anyway spends
// the most time this package can spend to produce a result it cannot carry. The time bounds below are loose by two
// orders of magnitude — before the short-circuit these cases ran 12.7 s and 334 ms.
func TestBelowRangeReportsErrRange(t *testing.T) {
	for _, c := range []struct {
		what string
		run  func() (decimal.Decimal, error)
	}{
		{"sigPow(10, -1000.5)", func() (decimal.Decimal, error) { return sigPow(decTen, decimal.New(-10005, -1), testSig) }},
		{"sigPow(10, -5000)", func() (decimal.Decimal, error) { return sigPow(decTen, decimal.NewFromInt(-5000), testSig) }},
		{"sigPow(2, -1E6)", func() (decimal.Decimal, error) { return sigPow(decTwo, decimal.New(-1, 6), testSig) }},
		{"sigExp(-3000)", func() (decimal.Decimal, error) { return sigExp(decimal.NewFromInt(-3000), testSig) }},
		{"sigExp(-1E6)", func() (decimal.Decimal, error) { return sigExp(decimal.New(-1, 6), testSig) }},
		// sigLn falls out of range only through its near-1 branch, where the result follows d-1 rather than d
		{"sigLn(1 + 1E-1005)", func() (decimal.Decimal, error) {
			return sigLn(decOne.Add(decPow10(-1005)), testSig)
		}},
		// and sigDiv only past the value range, which is two orders of magnitude deeper
		{"sigDiv(1E-60, 1E100000)", func() (decimal.Decimal, error) {
			return sigDiv(decPow10(-60), decPow10(100000), testSig)
		}},
	} {
		start := time.Now()
		d, err := c.run()
		elapsed := time.Since(start)
		// the error is what distinguishes an underflow from a genuine zero, so it is the contract, not the value
		assert.Check(t, errors.Is(err, mu.ErrRange), "%s = %s, err = %v, want ErrRange", c.what, d, err)
		assert.Check(t, elapsed < time.Second, "%s took %s, want a short-circuit", c.what, elapsed)
	}

	// and it survives the wrapping every special conversion puts it through
	_, err := Convert(decimal.NewFromInt(-1200), "B", "1")
	assert.Check(t, errors.Is(err, mu.ErrRange), "dec.Convert(-1200, B, 1): err = %v, want ErrRange", err)
}

// The bottom of the range is the only saturating end that flushes. A large result saturates the estimate too, but
// sigPlacesAt floors it at zero places and PowWithPrecision then builds the integer factor exactly, so 1E400 is a
// perfectly good answer that must not be thrown away.
func TestBelowRangeBounds(t *testing.T) {
	for _, c := range []struct {
		exp10 int
		want  bool
	}{
		{0, false}, {-34, false}, {minExp10 + 1, false},
		{minExp10, true}, {-100000, true},
		{-minExp10, false}, {100000, false},
	} {
		assert.Equal(t, belowRange(c.exp10), c.want, "belowRange(%d)", c.exp10)
	}
	// the value range is the same test two orders of magnitude deeper: a number can be carried well past where a
	// function can be evaluated into one
	assert.Check(t, !belowValueRange(minExp10), "belowValueRange(%d)", minExp10)
	assert.Check(t, belowValueRange(minValueExp10), "belowValueRange(%d)", minValueExp10)

	// nothing the estimators can produce slips past the test, including the saturating float64 paths
	assert.Check(t, belowRange(estExp10(decTen, decimal.NewFromInt(-100000))), "estExp10 saturated low")
	assert.Check(t, belowRange(clampExp10(math.Inf(-1))), "clampExp10(-Inf)")
	assert.Check(t, !belowRange(clampExp10(math.NaN())), "clampExp10(NaN) must not read as out of range")

	// a base too large for float64 saturates estExp10's mantissa refinement instead, which has to fall back to the
	// exponent rather than reading the Inf as a magnitude
	big10E400 := decPow10(400)
	f, _ := big10E400.Float64()
	assert.Check(t, math.IsInf(f, 0), "1E400 must overflow float64 for this case to exercise the fallback")
	assert.Equal(t, estExp10(big10E400, decimal.NewFromInt(2)), 800, "estExp10(1E400, 2)")

	p, err := sigPow(decTen, decimal.NewFromInt(400), testSig)
	assert.NilError(t, err)
	assert.Equal(t, p.Cmp(decPow10(400)), 0, "sigPow(10, 400) = %s, want exactly 1E400", p)
}

func TestSigPlacesAtBounds(t *testing.T) {
	for _, exp10 := range []int{-100000, -1000, -34, -1, 0, 1, 33, 34, 100, 1000, 100000} {
		for _, sig := range []int32{1, Precision, Precision + 6} {
			p := sigPlacesAt(exp10, sig)
			assert.Check(t, p >= 0, "sigPlacesAt(%d, %d) = %d, want >= 0", exp10, sig, p)

			ip := iterPlaces(exp10, sig)
			assert.Check(t, ip >= 0, "iterPlaces(%d, %d) = %d, want >= 0", exp10, sig, ip)
			assert.Check(t, ip <= sigPlaces(minExp10, sig),
				"iterPlaces(%d, %d) = %d, want <= %d", exp10, sig, ip, sigPlaces(minExp10, sig))
		}
	}
	// Within the bounds both are still just sigPlaces
	assert.Equal(t, sigPlacesAt(-10, Precision), sigPlaces(-10, Precision))
	assert.Equal(t, iterPlaces(-10, Precision), sigPlaces(-10, Precision))

	// The count a cheap path derives is not capped at all: 1E-1200 asks for the places it needs
	assert.Equal(t, sigPlacesAt(-1200, Precision), sigPlaces(-1200, Precision))

	// And iterPlaces' cap cannot bind on anything belowRange lets through, which is what keeps the full working
	// precision true right down to the bottom of the range
	for _, exp10 := range []int{minExp10 + 1, minExp10 + 33, -968, -900} {
		assert.Check(t, !belowRange(exp10), "belowRange(%d) must be false for this case to mean anything", exp10)
		assert.Equal(t, iterPlaces(exp10, Precision), sigPlaces(exp10, Precision),
			"iterPlaces(%d, %d) must not clamp an in-range exponent", exp10, Precision)
	}
}

func TestTrimZeros(t *testing.T) {
	for _, c := range []struct {
		in      string
		wantExp int32 // the scale left once the padding is gone
	}{
		{"0.1000000000000000000000000000000000", -1}, // what ratToDecimal makes of 1/10
		{"1.500", -1},
		{"-2.500", -1},
		{"100", 2}, // zeros left of the point count too: 100 is 1E2
		{"1E-60", -60},
		{"12345678901234567890.123456789", -9},
		{"0", 0},      // zero is left exactly as it came in,
		{"0.000", -3}, // scale and all
		// More trailing zeros than the pow10 table holds, so the search has to run more than once
		{"1" + strings.Repeat("0", 200), 200},
		{"7" + strings.Repeat("0", 130) + "." + strings.Repeat("0", 130), 130},
	} {
		in, err := decimal.NewFromString(c.in)
		assert.NilError(t, err)
		// captured before the call: comparing the result against `in` afterwards would compare it against whatever
		// trimZeros had left there, so a helper that stripped the zeros in place would pass
		before := in.String()
		got := trimZeros(in)
		assert.Equal(t, in.String(), before, "trimZeros(%s) mutated its argument", c.in)
		assert.Check(t, got.Cmp(in) == 0, "trimZeros(%s) = %s changed the value", c.in, got)
		assert.Equal(t, got.Exponent(), c.wantExp, "trimZeros(%s) = %s", c.in, got)
	}
}

func TestDecExp10(t *testing.T) {
	for _, c := range []struct {
		dec  string
		want int
	}{
		{"1", 0}, {"9.999", 0}, {"10", 1}, {"99", 1}, {"100", 2},
		{"0.1", -1}, {"0.999", -1}, {"0.01", -2}, {"1E-60", -60}, {"-1E-60", -60},
		{"-1234.5", 3}, {"1.000000000000000000000000000000000", 0},
	} {
		d, err := decimal.NewFromString(c.dec)
		assert.NilError(t, err)
		assert.Equal(t, decExp10(d), c.want, "decExp10(%s)", c.dec)
	}
}

func TestNumDigits(t *testing.T) {
	digits := func(c *big.Int) int { return len(new(big.Int).Abs(c).String()) }

	for e := 0; e <= 140; e++ {
		p := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(e)), nil)
		for _, c := range []*big.Int{
			p,
			new(big.Int).Sub(p, big.NewInt(1)),
			new(big.Int).Add(p, big.NewInt(1)),
			new(big.Int).Neg(p),
		} {
			if c.Sign() == 0 {
				continue
			}
			assert.Equal(t, numDigits(decimal.NewFromBigInt(c, 0)), digits(c), "numDigits(%s)", c)
		}
	}

	for lead := 1; lead <= 9; lead++ {
		c, ok := new(big.Int).SetString(strings.Repeat(strconv.Itoa(lead), 25), 10)
		assert.Assert(t, ok)
		assert.Equal(t, numDigits(decimal.NewFromBigInt(c, 0)), 25, "%s", c)
	}

	assert.Equal(t, numDigits(decimal.Decimal{}), 1, "zero")
	assert.Equal(t, numDigits(decimal.New(0, -5)), 1, "zero with a scale")
}

func TestNumDigitsVsDecimalLibrary(t *testing.T) {
	// See numDigits in decprec.go: decimal.NumDigits() is off by one for these
	for _, s := range []string{"1000000000000000", "1000000000000001", "1000000000000002"} {
		c, ok := new(big.Int).SetString(s, 10)
		assert.Assert(t, ok)
		d := decimal.NewFromBigInt(c, 0)
		assert.Equal(t, numDigits(d), 16, "numDigits(%s)", s)
		assert.Equal(t, d.NumDigits(), 15, "decimal.NumDigits(%s) — remove this test if upstream fixes it", s)
	}
}

// ratToDecimal keeps an integral factor exact rather than rounding it to Precision digits, which matters for large
// exact constants
func TestRatToDecimalKeepsIntegersExact(t *testing.T) {
	r, ok := new(big.Rat).SetString("602214076000000000000000")
	assert.Assert(t, ok)
	assert.Equal(t, ratToDecimal(r).String(), "602214076000000000000000")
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
		got, err := Convert(decimal.New(1, 0), c.from, c.to)
		assert.NilError(t, err, "%s -> %s", c.from, c.to)
		assert.Equal(t, got.String(), c.want, "1 %s -> %s", c.from, c.to)
	}
}
