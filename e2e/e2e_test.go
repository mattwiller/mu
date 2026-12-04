package e2e_test

import (
	"encoding/xml"
	"errors"
	"fmt"
	"math"
	"math/big"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/cockroachdb/apd/v3"
	gvdecimal "github.com/govalues/decimal"
	"github.com/mattwiller/mu"
	muapd "github.com/mattwiller/mu/apd"
	"github.com/mattwiller/mu/dec"
	"github.com/mattwiller/mu/govalues"
	"github.com/shopspring/decimal"
	"gotest.tools/v3/assert"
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

// convCase is one known conversion pair driven through every backend. tol is the relative tolerance for float64
// comparisons; exact marks linear cases whose result is exactly representable in every backend, checked with exact
// equality instead of a tolerance.
type convCase struct {
	name     string
	x        float64
	from, to string
	want     float64
	tol      float64
	exact    bool
}

var convCases = []convCase{
	// Simple ratio: y = x*a.
	{name: "kg -> [lb_av]", x: 1, from: "kg", to: "[lb_av]", want: 2.2046226218487757, tol: 1e-15},
	{name: "[lb_av] -> kg", x: 1, from: "[lb_av]", to: "kg", want: 0.45359237, tol: 1e-15},
	// Affine with a positive offset: y = x*9/5 + 32.
	{name: "Cel -> [degF]", x: 100, from: "Cel", to: "[degF]", want: 212, tol: 1e-15, exact: true},
	// Affine with a negative offset: y = (x - 32)*5/9 = x*5/9 - 160/9.
	{name: "[degF] -> Cel", x: 68, from: "[degF]", to: "Cel", want: 20, tol: 1e-15, exact: true},
	{name: "[degF] -> Cel", x: 32, from: "[degF]", to: "Cel", want: 0, tol: 1e-15},
	// Affine between two special scales: 50 Cel = 40 [degRe].
	{name: "Cel -> [degRe]", x: 50, from: "Cel", to: "[degRe]", want: 40, tol: 1e-15, exact: true},
	// Transcendental specials: logarithms. pH 7 = 1e-7 mol/L, and back.
	{name: "[pH] -> mol/L", x: 7, from: "[pH]", to: "mol/L", want: 1e-7, tol: 1e-12},
	{name: "mol/L -> [pH]", x: 1e-7, from: "mol/L", to: "[pH]", want: 7, tol: 1e-12},
	// 20 dB = ratio 100.
	{name: "dB -> 1", x: 20, from: "dB", to: "1", want: 100, tol: 1e-12},
}

// TestEndToEnd drives every case through all five backends and checks each result against the known
// value (exactly where marked) as well as against the float64 result: the decimal results must match it within
// tolerance, and the big.Rat result must match it exactly for linear conversions.
func TestEndToEnd(t *testing.T) {
	for _, c := range convCases {
		t.Run(c.name, func(t *testing.T) {
			fromU, err := mu.Parse(c.from)
			assert.NilError(t, err)
			toU, err := mu.Parse(c.to)
			assert.NilError(t, err)

			// float64 and big.Rat
			rc, err := mu.NewConverterFromUnits(fromU, toU)
			assert.NilError(t, err)
			_, _, linear := rc.Coefficients()

			got, err := rc.Float64(c.x)
			assert.NilError(t, err, "Float64")
			assert.Check(t, relDiff(got, c.want) <= c.tol,
				"Float64: %v %s = %v %s, want %v", c.x, c.from, got, c.to, c.want)

			z, err := rc.Rat(new(big.Rat), new(big.Rat).SetFloat64(c.x))
			assert.NilError(t, err, "Rat")
			zf, _ := z.Float64()
			assert.Check(t, relDiff(zf, c.want) <= c.tol,
				"Rat: %v %s = %s %s, want %v", c.x, c.from, z, c.to, c.want)
			if c.exact {
				wantRat := new(big.Rat).SetFloat64(c.want)
				assert.Check(t, z.Cmp(wantRat) == 0,
					"Rat: %v %s = %s %s, want exactly %s", c.x, c.from, z, c.to, wantRat)
			}
			if linear {
				assert.Check(t, zf == got,
					"Rat and Float64 disagree on linear conversion: %s vs %v", z, got)
			} else {
				assert.Check(t, relDiff(zf, got) <= c.tol,
					"Rat and Float64 disagree: %s vs %v", z, got)
			}

			// dec
			dc, err := dec.NewConverterFromUnits(fromU, toU)
			assert.NilError(t, err)
			dd, err := dc.Convert(decimal.NewFromFloat(c.x))
			assert.NilError(t, err, "dec Convert")
			df, _ := dd.Float64()
			assert.Check(t, relDiff(df, c.want) <= c.tol,
				"dec: %v %s = %s %s, want %v", c.x, c.from, dd, c.to, c.want)
			if c.exact {
				assert.Check(t, dd.Cmp(decimal.NewFromFloat(c.want)) == 0,
					"dec: %v %s = %s %s, want exactly %v", c.x, c.from, dd, c.to, c.want)
			}
			assert.Check(t, relDiff(df, got) <= c.tol,
				"dec and Float64 disagree: %s vs %v", dd, got)

			// apd
			ac, err := muapd.NewConverterFromUnits(fromU, toU)
			assert.NilError(t, err)
			ax, err := new(apd.Decimal).SetFloat64(c.x)
			assert.NilError(t, err)
			ad, err := ac.Convert(ax)
			assert.NilError(t, err, "apd Convert")
			af, err := ad.Float64()
			assert.NilError(t, err, "apd Float64")
			assert.Check(t, relDiff(af, c.want) <= c.tol,
				"apd: %v %s = %s %s, want %v", c.x, c.from, ad, c.to, c.want)
			if c.exact {
				aw, err := new(apd.Decimal).SetFloat64(c.want)
				assert.NilError(t, err)
				assert.Check(t, ad.Cmp(aw) == 0,
					"apd: %v %s = %s %s, want exactly %v", c.x, c.from, ad, c.to, c.want)
			}
			assert.Check(t, relDiff(af, got) <= c.tol,
				"apd and Float64 disagree: %s vs %v", ad, got)

			// govalues
			gc, err := govalues.NewConverterFromUnits(fromU, toU)
			assert.NilError(t, err)
			gx, err := gvdecimal.NewFromFloat64(c.x)
			assert.NilError(t, err)
			gd, err := gc.Convert(gx)
			assert.NilError(t, err, "govalues Convert")
			gf, ok := gd.Float64()
			assert.Assert(t, ok, "govalues Float64")
			assert.Check(t, relDiff(gf, c.want) <= c.tol,
				"govalues: %v %s = %s %s, want %v", c.x, c.from, gd, c.to, c.want)
			if c.exact {
				gw, err := gvdecimal.NewFromFloat64(c.want)
				assert.NilError(t, err)
				assert.Check(t, gd.Cmp(gw) == 0,
					"govalues: %v %s = %s %s, want exactly %v", c.x, c.from, gd, c.to, c.want)
			}
			assert.Check(t, relDiff(gf, got) <= c.tol,
				"govalues and Float64 disagree: %s vs %v", gd, got)
		})
	}
}

type conformanceCase struct {
	ID      string `xml:"id,attr"`
	Value   string `xml:"value,attr"`
	SrcUnit string `xml:"srcUnit,attr"`
	DstUnit string `xml:"dstUnit,attr"`
	Outcome string `xml:"outcome,attr"`
}

func sigFigs(s string) int {
	s = strings.TrimSpace(s)
	if i := strings.IndexAny(s, "eE"); i >= 0 {
		s = s[:i]
	}
	s = strings.TrimPrefix(s, "-")
	s = strings.TrimPrefix(s, "+")
	s = strings.Replace(s, ".", "", 1)
	s = strings.TrimLeft(s, "0")
	return len(s)
}

func TestE2EConformance(t *testing.T) {
	data, err := os.ReadFile("../testdata/UcumFunctionalTests.xml")
	assert.NilError(t, err, "read testdata")
	var doc struct {
		Conversion struct {
			Cases []conformanceCase `xml:"case"`
		} `xml:"conversion"`
	}
	assert.NilError(t, xml.Unmarshal(data, &doc), "parse testdata")
	n := len(doc.Conversion.Cases)
	for _, c := range doc.Conversion.Cases {
		t.Run(c.ID, func(t *testing.T) {
			x, err := strconv.ParseFloat(strings.TrimSpace(c.Value), 64)
			assert.NilError(t, err, "case %s: bad value %q", c.ID, c.Value)
			want, err := strconv.ParseFloat(strings.TrimSpace(c.Outcome), 64)
			assert.NilError(t, err, "case %s: bad outcome %q", c.ID, c.Outcome)

			checkAgreement(t, c.SrcUnit, c.DstUnit, x)

			tol := 0.5 * math.Pow(10, float64(1-sigFigs(c.Outcome)))
			if tol < 1e-9 {
				tol = 1e-9
			}

			fromU, err := mu.Parse(c.SrcUnit)
			assert.NilError(t, err, "case %s: Parse(%q)", c.ID, c.SrcUnit)
			toU, err := mu.Parse(c.DstUnit)
			assert.NilError(t, err, "case %s: Parse(%q)", c.ID, c.DstUnit)

			// float64
			got, err := mu.Convert(x, c.SrcUnit, c.DstUnit)
			assert.NilError(t, err, "case %s: Convert(%v, %q, %q)", c.ID, x, c.SrcUnit, c.DstUnit)
			d := relDiff(got, want)
			assert.Check(t, d <= tol, "case %s: Float64: %v %s = %v %s, want %v (rel diff %g > %g)",
				c.ID, x, c.SrcUnit, got, c.DstUnit, want, d, tol)

			// big.Rat
			rc, err := mu.NewConverterFromUnits(fromU, toU)
			assert.NilError(t, err, "case %s: NewConverterFromUnits", c.ID)
			z, err := rc.Rat(new(big.Rat), new(big.Rat).SetFloat64(x))
			assert.NilError(t, err, "case %s: Rat", c.ID)
			zf, _ := z.Float64()
			d = relDiff(zf, want)
			assert.Check(t, d <= tol, "case %s: Rat: %v %s = %s %s, want %v (rel diff %g > %g)",
				c.ID, x, c.SrcUnit, z, c.DstUnit, want, d, tol)

			// dec
			dc, err := dec.NewConverterFromUnits(fromU, toU)
			assert.NilError(t, err, "case %s: dec.NewConverterFromUnits", c.ID)
			dd, err := dc.Convert(decimal.NewFromFloat(x))
			assert.NilError(t, err, "case %s: dec Convert", c.ID)
			df, _ := dd.Float64()
			d = relDiff(df, want)
			assert.Check(t, d <= tol, "case %s: dec: %v %s = %s %s, want %v (rel diff %g > %g)",
				c.ID, x, c.SrcUnit, dd, c.DstUnit, want, d, tol)

			// apd
			ac, err := muapd.NewConverterFromUnits(fromU, toU)
			assert.NilError(t, err, "case %s: apd.NewConverterFromUnits", c.ID)
			ax, err := new(apd.Decimal).SetFloat64(x)
			assert.NilError(t, err, "case %s: apd SetFloat64", c.ID)
			ad, err := ac.Convert(ax)
			assert.NilError(t, err, "case %s: apd Convert", c.ID)
			af, err := ad.Float64()
			assert.NilError(t, err, "case %s: apd Float64", c.ID)
			d = relDiff(af, want)
			assert.Check(t, d <= tol, "case %s: apd: %v %s = %s %s, want %v (rel diff %g > %g)",
				c.ID, x, c.SrcUnit, ad, c.DstUnit, want, d, tol)
		})
	}
	assert.Check(t, n >= 25, "only %d conversion cases found, expected the full suite", n)
}

func safeDecConvert(from, to string, x float64) (d decimal.Decimal, err error, panicVal any) {
	defer func() { panicVal = recover() }()
	d, err = dec.Convert(decimal.NewFromFloat(x), from, to)
	return d, err, nil
}

// decTol is the agreement tolerance between the two decimal backends. Both carry 34 significant digits, so anything
// past this is a real disagreement rather than a rounding difference. float64, at ~15 digits, is far too coarse to
// police that: it can only catch a backend flushing a result to zero, never one silently returning 25 digits where 34
// were promised.
var decTol = ratPow10(-30)

func ratPow10(e int) *big.Rat {
	n := e
	if n < 0 {
		n = -n
	}
	p := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(n)), nil)
	if e >= 0 {
		return new(big.Rat).SetInt(p)
	}
	return new(big.Rat).SetFrac(big.NewInt(1), p)
}

// apdRat converts an apd result to an exact rational. Text('f') never uses an exponent, so the string always parses.
func apdRat(t *testing.T, d *apd.Decimal) *big.Rat {
	t.Helper()
	r, ok := new(big.Rat).SetString(d.Text('f'))
	assert.Assert(t, ok, "apd result %s is not a decimal number", d)
	return r
}

// sigDigits counts the digits d actually carries. Rounding to a number of decimal places pads the coefficient out with
// trailing zeros, so NumDigits reports the width of the representation rather than the precision behind it — a result
// that kept only 18 digits still presents as 34, which is exactly how a backend loses digits without anyone noticing.
func sigDigits(d decimal.Decimal) int {
	c := new(big.Int).Abs(d.Coefficient())
	if c.Sign() == 0 {
		return 0
	}
	ten, q, m := big.NewInt(10), new(big.Int), new(big.Int)
	for {
		q.QuoRem(c, ten, m)
		if m.Sign() != 0 {
			return len(c.String())
		}
		c.Set(q)
	}
}

func relDiffRat(got, want *big.Rat) *big.Rat {
	d := new(big.Rat).Sub(got, want)
	if want.Sign() == 0 {
		return d.Abs(d)
	}
	return d.Abs(d.Quo(d, want))
}

// f64NormalMin is the smallest positive normal float64.
const f64NormalMin = 2.2250738585072014e-308

var (
	f64MaxRat = new(big.Rat).SetFloat64(math.MaxFloat64)
	f64MinRat = new(big.Rat).SetFloat64(f64NormalMin)
)

func f64Magnitude(r *big.Rat) int {
	if r.Sign() == 0 {
		return 0
	}
	a := new(big.Rat).Abs(r)
	switch {
	case a.Cmp(f64MaxRat) > 0:
		return 1
	case a.Cmp(f64MinRat) < 0:
		return -1
	}
	return 0
}

var sentinelErrs = []error{mu.ErrUnknownUnit, mu.ErrIncommensurable, mu.ErrSyntax, mu.ErrSpecialContext, mu.ErrComplexity}

func sentinelOf(err error) error {
	for _, s := range sentinelErrs {
		if errors.Is(err, s) {
			return s
		}
	}
	return nil
}

func checkAgreement(t *testing.T, from, to string, x float64) {
	t.Helper()

	f, ferr := mu.Convert(x, from, to)

	dv, derr, dpanic := safeDecConvert(from, to, x)
	if !assert.Check(t, dpanic == nil, "%v %s -> %s: dec.Convert panicked: %v", x, from, to, dpanic) {
		derr = fmt.Errorf("dec.Convert panicked: %v", dpanic)
	}

	ax, err := new(apd.Decimal).SetFloat64(x)
	assert.NilError(t, err)
	av, aerr := muapd.Convert(ax, from, to)

	if s := sentinelOf(ferr); s != nil {
		assert.Check(t, errors.Is(derr, s),
			"%v %s -> %s: float64 reported %v, want dec to report the same: got %v, err=%v", x, from, to, ferr, dv, derr)
		assert.Check(t, errors.Is(aerr, s),
			"%v %s -> %s: float64 reported %v, want apd to report the same: got %v, err=%v", x, from, to, ferr, av, aerr)
		return
	}
	if ferr != nil && math.IsNaN(f) {
		assert.Check(t, errors.Is(derr, mu.ErrRange),
			"%v %s -> %s: float64 rejected the value as outside the function's domain (%v), want dec to agree with ErrRange; got %v, err=%v",
			x, from, to, ferr, dv, derr)
		assert.Check(t, errors.Is(aerr, mu.ErrRange),
			"%v %s -> %s: float64 rejected the value as outside the function's domain (%v), want apd to agree with ErrRange; got %v, err=%v",
			x, from, to, ferr, av, aerr)
		return
	}

	checkVsFloat64 := func(backend string, got *big.Rat, shown any) {
		t.Helper()
		switch f64Magnitude(got) {
		case 1:
			assert.Check(t, false,
				"%v %s -> %s: %s returned %v, which overflows float64, yet float64 returned %v without error",
				x, from, to, backend, shown, f)
		case -1:
			assert.Check(t, math.Abs(f) < f64NormalMin,
				"%v %s -> %s: %s returned %v, which underflows float64, yet float64 returned %v",
				x, from, to, backend, shown, f)
		default:
			gf, _ := got.Float64()
			assert.Check(t, (gf == 0) == (f == 0) && relDiff(gf, f) <= 1e-9,
				"%v %s -> %s: %s disagrees with float64: %s=%v float64=%v", x, from, to, backend, backend, shown, f)
		}
	}

	decOK, apdOK := derr == nil, aerr == nil
	if ferr != nil {
		// float64 has run out of exponent, fall back to comparing decimal results to one another
		assert.Check(t, decOK == apdOK,
			"%v %s -> %s: float64 reported %v; dec and apd disagree on whether the result is representable: dec=%v err=%v, apd=%v err=%v",
			x, from, to, ferr, dv, derr, av, aerr)
		if !decOK {
			assert.Check(t, errors.Is(derr, mu.ErrRange),
				"%v %s -> %s: dec.Convert failed for a reason other than range: %v", x, from, to, derr)
		}
		if !apdOK {
			assert.Check(t, errors.Is(aerr, mu.ErrRange),
				"%v %s -> %s: apd.Convert failed for a reason other than range: %v", x, from, to, aerr)
		}
	} else {
		decOK = assert.Check(t, derr == nil, "%v %s -> %s: dec.Convert returned an unexpected error: %v", x, from, to, derr)
		if decOK {
			checkVsFloat64("dec", dv.Rat(), dv)
		}
		apdOK = assert.Check(t, aerr == nil, "%v %s -> %s: apd.Convert returned an unexpected error: %v", x, from, to, aerr)
		if apdOK {
			checkVsFloat64("apd", apdRat(t, av), av)
		}
	}

	if decOK && apdOK {
		dr, ar := dv.Rat(), apdRat(t, av)
		assert.Check(t, (dr.Sign() == 0) == (ar.Sign() == 0),
			"%v %s -> %s: one backend flushed the result to zero: dec=%s apd=%s", x, from, to, dv, av)
		rel := relDiffRat(dr, ar)
		assert.Check(t, rel.Cmp(decTol) <= 0,
			"%v %s -> %s: dec and apd disagree beyond 1e-30: dec=%s apd=%s (rel err %s)",
			x, from, to, dv, av, rel.FloatString(40))
	}
}

var specialUnits = []struct {
	code   string
	base   string
	values []float64
}{
	{"Cel", "K", []float64{-273.15, -40, 0, 37, 100}},
	{"[degF]", "K", []float64{-400, 32, 98.6, 212}},
	{"[degRe]", "K", []float64{-1, 0, 50, 80}},
	{"[pH]", "mol/l", []float64{-1, 0, 3.5, 7, 10.5, 20.5, 40}},
	// 800 Np and 400 B are e^800 and 1E400 in the base unit: ordinary values on their own scale that leave float64's
	// exponent range entirely, which is where a decimal backend has to stand on its own.
	{"Np", "1", []float64{-100, -1, 0, 0.5, 1, 2, 800}},
	{"B", "1", []float64{-205, -1, 0, 0.5, 1, 20, 400}},
	{"B[SPL]", "10*-5.Pa", []float64{-100, -1, 0, 0.5, 1}},
	{"B[V]", "V", []float64{-100, -1, 0, 0.5, 1}},
	{"B[mV]", "mV", []float64{-100, -1, 0, 0.5, 1}},
	{"B[uV]", "uV", []float64{-100, -1, 0, 0.5, 1}},
	{"B[10.nV]", "nV", []float64{-100, -1, 0, 0.5, 1}},
	{"B[W]", "W", []float64{-100, -1, 0, 0.5, 1}},
	{"B[kW]", "kW", []float64{-100, -1, 0, 0.5, 1}},
	{"[hp'_X]", "1", []float64{-1, 0, 1, 10, 100}},
	{"[hp'_C]", "1", []float64{-1, 0, 1, 10, 100}},
	{"[hp'_M]", "1", []float64{-1, 0, 1, 10, 100}},
	{"[hp'_Q]", "1", []float64{-1, 0, 1, 10, 40}},
	{"[p'diop]", "rad", []float64{-1, 0, 0.5, 1}},
	{"%[slope]", "deg", []float64{-45, 0, 1, 45}},
	{"[m/s2/Hz^(1/2)]", "m2/s4/Hz", []float64{0, 1, 4, 100}},
	{"bit_s", "1", []float64{-300, -1, 0, 1, 8}},
}

func TestSpecialUnitCrossBackendMatrix(t *testing.T) {
	for _, su := range specialUnits {
		t.Run(su.code, func(t *testing.T) {
			for _, x := range su.values {
				t.Run(fmt.Sprintf("%g", x), func(t *testing.T) {
					checkAgreement(t, su.base, su.code, x)
					checkAgreement(t, su.code, su.base, x)
				})
			}
		})
	}
}

// specialExtremes drives the magnitudes that motivate a decimal backend in the first place: homeopathic potencies are
// labelled at dilutions no float64 can express with any precision, and the logarithmic units reach as far below 1 as
// their argument allows. want is the exact expected result, or "" where the true value does not terminate.
//
// The linear -> special direction matters as much as its inverse and is not reachable from specialUnits, which only
// ever feeds a special unit's own scale into both directions: here the small magnitude lands on the *argument* of the
// inverse function rather than on the result, so a backend that loses it fails by erroring rather than by returning
// zero.
var specialExtremes = []struct {
	from, to string
	x        float64
	want     string
}{
	{"1", "[hp'_C]", 1e-60, "30"},   // 30C, a potency sold off the shelf
	{"[hp'_C]", "1", 30, "1E-60"},   //
	{"1", "[hp'_X]", 1e-100, "100"}, // 100X
	{"[hp'_X]", "1", 100, "1E-100"}, //
	{"1", "[hp'_M]", 1e-300, "100"}, // 100M
	{"[hp'_M]", "1", 100, "1E-300"}, //
	// Q10. hpQ is the one member of the family with no decimal-native pair — log10(50000) is not exact — so it keeps
	// the float64 fallback by design and its result is only float64-accurate. Agreement is on test here, not exactness.
	{"1", "[hp'_Q]", 1.024e-47, ""},
	{"[hp'_Q]", "1", 10, ""},
	{"mol/l", "[pH]", 1e-45, "45"}, // past any chemistry, but the scale is defined there
	{"[pH]", "mol/l", 45, "1E-45"}, //
	{"1", "B", 1e-100, "-100"},     // -1000 dB, a DSP silence sentinel
	{"B", "1", -100, "1E-100"},     //
	// 2^-200: the float64 input is the shortest form that round-trips, not the exact power of two, so its base-2
	// logarithm is not the round number it looks like. apd's table carries the full expansion and does check for -200.
	{"1", "bit_s", 6.223015277861142e-61, ""},
	{"bit_s", "1", -200, ""},
	{"1", "Np", 7.175095973164411e-66, ""},
	{"Np", "1", -150, ""},
	{"W", "B[W]", 1e-60, "-60"},
	{"B[W]", "W", -57, "1E-57"},
	// Past float64 altogether, in both directions: float64 reports ErrRange going up and silently flushes to zero
	// coming down, and neither says anything about what the decimal backends should do.
	{"B", "1", 400, "1E400"},
	{"[hp'_M]", "1", 200, "1E-600"},
	{"[pH]", "mol/l", 400, "1E-400"},
	{"Np", "1", 800, ""}, // e^800; irrational, so only agreement is on test
	// Just above the bottom of dec's range, where a place count capped at a fixed depth rather than derived from the
	// working range starts eating significant digits without erroring — nine of them, here, with no error to say so.
	// The result is ~1E-991, so float64 can only see that it underflows; the cross-backend comparison against apd is
	// what measures it. This one case costs about twelve seconds — the deepest Pow in the suite by far — for the
	// reason sigPow's deferred exponent split describes: the fractional factor is evaluated at the place count the
	// whole result needs. TestSpecialUnitPastFloat64Input reaches the same band through the divide-and-log direction
	// in microseconds; this is here for the Pow direction, which nothing else exercises that deep.
	{"B", "1", -990.5, ""},
}

// TestSpecialUnitExtremeMagnitudes is the reason the decimal backends exist: most cases here are values float64 can
// still hold but cannot represent to anything like 34 digits, and several are ordinary labelled quantities; the last
// few leave float64's range entirely, where the decimal backends have only each other to answer to.
func TestSpecialUnitExtremeMagnitudes(t *testing.T) {
	for _, c := range specialExtremes {
		t.Run(fmt.Sprintf("%g %s -> %s", c.x, c.from, c.to), func(t *testing.T) {
			checkAgreement(t, c.from, c.to, c.x)
			if c.want == "" {
				return
			}
			want, err := decimal.NewFromString(c.want)
			assert.NilError(t, err)

			d, derr, dpanic := safeDecConvert(c.from, c.to, c.x)
			assert.Assert(t, dpanic == nil)
			if assert.Check(t, derr == nil, "dec.Convert: %v", derr) {
				assert.Check(t, d.Cmp(want) == 0,
					"dec: %v %s -> %s = %s, want exactly %s", c.x, c.from, c.to, d, want)
			}

			ax, err := new(apd.Decimal).SetFloat64(c.x)
			assert.NilError(t, err)
			av, aerr := muapd.Convert(ax, c.from, c.to)
			if assert.Check(t, aerr == nil, "apd.Convert: %v", aerr) {
				assert.Check(t, relDiffRat(apdRat(t, av), want.Rat()).Sign() == 0,
					"apd: %v %s -> %s = %s, want exactly %s", c.x, c.from, c.to, av, want)
			}
		})
	}
}

// TestSpecialUnitPastFloat64Input covers the magnitudes specialExtremes cannot reach at all: its x is a float64, and
// 1e-1200 is not one. These values arrive as decimals from the caller and land on the *argument* of an inverse special
// function, so an intermediate quotient rounded at a fixed depth flushes to zero and the conversion fails with a
// domain error — for a result that is an ordinary small integer.
func TestSpecialUnitPastFloat64Input(t *testing.T) {
	for _, c := range []struct{ x, from, to, want string }{
		{"1E-1008", "1", "B", "-1008"},
		{"1E-1200", "1", "B", "-1200"},
		{"1E-1200", "1", "bit_s", ""}, // log2, so the result does not terminate
		{"1E-1200", "mol/l", "[pH]", "1200"},
		// The same band as the -990.5 B case in specialExtremes, approached from the other side and for a fraction of
		// the cost: no Pow, just a quotient that a place count capped at a fixed depth rounds from 34 significant
		// digits to ten. A short coefficient would survive that rounding and prove nothing, so this one carries the
		// full 34 digits.
		{"3.162277660168379331998893544432719E-991", "1", "B", ""},
	} {
		t.Run(fmt.Sprintf("%s %s -> %s", c.x, c.from, c.to), func(t *testing.T) {
			dx, err := decimal.NewFromString(c.x)
			assert.NilError(t, err)
			dv, derr := dec.Convert(dx, c.from, c.to)
			assert.NilError(t, derr, "dec.Convert(%s, %s, %s)", c.x, c.from, c.to)

			ax, _, err := apd.NewFromString(c.x)
			assert.NilError(t, err)
			av, aerr := muapd.Convert(ax, c.from, c.to)
			assert.NilError(t, aerr, "apd.Convert(%s, %s, %s)", c.x, c.from, c.to)

			rel := relDiffRat(dv.Rat(), apdRat(t, av))
			assert.Check(t, rel.Cmp(decTol) <= 0,
				"%s %s -> %s: dec and apd disagree: dec=%s apd=%s (rel err %s)",
				c.x, c.from, c.to, dv, av, rel.FloatString(40))

			if c.want == "" {
				return
			}
			want, err := decimal.NewFromString(c.want)
			assert.NilError(t, err)
			assert.Check(t, dv.Cmp(want) == 0, "dec: %s %s -> %s = %s, want exactly %s", c.x, c.from, c.to, dv, want)
		})
	}
}

// TestSpecialUnitRoundTrip drives a value out through a special unit and back. A backend that quantizes on an absolute
// grid rather than a significant-digit one loses the value on the outbound leg, so the return leg cannot recover it.
func TestSpecialUnitRoundTrip(t *testing.T) {
	for _, c := range []struct {
		base, special, x string
		tol              *big.Rat
	}{
		{base: "1", special: "[hp'_C]", x: "1E-60"},
		{base: "1", special: "[hp'_M]", x: "1E-300"},
		{base: "1", special: "[hp'_X]", x: "1E-100"},
		{base: "1", special: "[hp'_Q]", x: "1.024E-47", tol: ratPow10(-15)},
		{base: "mol/l", special: "[pH]", x: "4.4668359215096346E-8"}, // pH 7.35, arterial blood
		{base: "mol/l", special: "[pH]", x: "1E-45"},
		{base: "1", special: "B", x: "1E-100"},
		{base: "1", special: "bit_s", x: "6.223015277861142E-61"},
		{base: "W", special: "B[W]", x: "1E-60"},
		{base: "1", special: "B", x: "1E400"}, // outside float64 on the way out and on the way back
		{base: "1", special: "[hp'_M]", x: "1E-600"},
	} {
		t.Run(fmt.Sprintf("%s %s", c.x, c.special), func(t *testing.T) {
			x, err := decimal.NewFromString(c.x)
			assert.NilError(t, err)

			out, err := dec.Convert(x, c.base, c.special)
			assert.NilError(t, err, "%s %s -> %s", c.x, c.base, c.special)
			back, err := dec.Convert(out, c.special, c.base)
			assert.NilError(t, err, "%s %s -> %s", out, c.special, c.base)

			tol := decTol
			if c.tol != nil {
				tol = c.tol
			}
			rel := relDiffRat(back.Rat(), x.Rat())
			assert.Check(t, rel.Cmp(tol) <= 0,
				"%s %s -> %s (%s) -> %s: round trip lost the value (rel err %s)",
				c.x, c.base, c.special, out, back, rel.FloatString(40))
		})
	}
}

// TestSpecialUnitSignificantDigits pins the package's headline claim: a result is carried to the full working
// precision whatever its magnitude. Every case here has an irrational result, so all 34 digits are meaningful; the
// bound allows one lost digit because a result whose 34th significant digit is zero carries only 33.
func TestSpecialUnitSignificantDigits(t *testing.T) {
	for _, c := range []struct{ from, to, x string }{
		{"[pH]", "mol/l", "7.35"},
		{"[pH]", "mol/l", "10.5"},
		{"[pH]", "mol/l", "20.5"},
		{"[pH]", "mol/l", "37.5"},
		{"B", "1", "-100.5"},
		{"[hp'_C]", "1", "10.25"}, // a half-integer C potency is an exact power of ten; a quarter is not
		{"[hp'_X]", "1", "30.5"},
		{"bit_s", "1", "-100.5"},
	} {
		t.Run(fmt.Sprintf("%s %s -> %s", c.x, c.from, c.to), func(t *testing.T) {
			x, err := decimal.NewFromString(c.x)
			assert.NilError(t, err)
			d, err := dec.Convert(x, c.from, c.to)
			assert.NilError(t, err)
			assert.Check(t, sigDigits(d) >= 33,
				"%s %s -> %s = %s: %d significant digits, want the full working precision",
				c.x, c.from, c.to, d, sigDigits(d))
		})
	}
}
