package mu

import (
	"encoding/xml"
	"math"
	"math/big"
	"os"
	"strconv"
	"strings"
	"testing"

	"gotest.tools/v3/assert"
	"gotest.tools/v3/assert/cmp"
)

// The official UCUM functional test suite, vendored from
// https://raw.githubusercontent.com/FHIR/Ucum-java/master/src/test/resources/UcumFunctionalTests.xml (copyright
// 2008-2009 Grahame Grieve and contributors, Eclipse Public License).

type ftCase struct {
	ID      string `xml:"id,attr"`
	Unit    string `xml:"unit,attr"`
	Valid   string `xml:"valid,attr"`
	Reason  string `xml:"reason,attr"`
	Value   string `xml:"value,attr"`
	SrcUnit string `xml:"srcUnit,attr"`
	DstUnit string `xml:"dstUnit,attr"`
	Outcome string `xml:"outcome,attr"`
	V1      string `xml:"v1,attr"`
	U1      string `xml:"u1,attr"`
	V2      string `xml:"v2,attr"`
	U2      string `xml:"u2,attr"`
	VRes    string `xml:"vRes,attr"`
	URes    string `xml:"uRes,attr"`
}

type functionalTests struct {
	XMLName    xml.Name `xml:"ucumTests"`
	Validation struct {
		Cases []ftCase `xml:"case"`
	} `xml:"validation"`
	Conversion struct {
		Cases []ftCase `xml:"case"`
	} `xml:"conversion"`
	Multiplication struct {
		Cases []ftCase `xml:"case"`
	} `xml:"multiplication"`
	Division struct {
		Cases []ftCase `xml:"case"`
	} `xml:"division"`
}

func loadFunctionalTests(t *testing.T) functionalTests {
	t.Helper()
	data, err := os.ReadFile("testdata/UcumFunctionalTests.xml")
	assert.NilError(t, err, "read testdata")
	var ft functionalTests
	assert.NilError(t, xml.Unmarshal(data, &ft), "parse testdata")
	return ft
}

// TestConformanceValidation drives every validation case of the official suite against Validate.
func TestConformanceValidation(t *testing.T) {
	ft := loadFunctionalTests(t)
	for _, c := range ft.Validation.Cases {
		err := Validate(c.Unit)
		switch c.Valid {
		case "true":
			assert.Check(t, cmp.Nil(err), "case %s: Validate(%q) should be valid", c.ID, c.Unit)
		case "false":
			assert.Check(t, err != nil, "case %s: Validate(%q) = nil, want invalid (%s)", c.ID, c.Unit, c.Reason)
		default:
			assert.Check(t, false, "case %s: unexpected valid=%q", c.ID, c.Valid)
		}
	}
	n := len(ft.Validation.Cases)
	assert.Check(t, n >= 500, "only %d validation cases found, expected the full suite", n)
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

// TestConformanceConversion drives every conversion case of the official suite against Convert. The suite's expected
// outcomes carry significant-figure rounding (e.g. 6.30 [in_i] -> 0.160 m) that we deliberately do not replicate, so
// the tolerance is derived from the number of significant figures in each expected outcome.
func TestConformanceConversion(t *testing.T) {
	ft := loadFunctionalTests(t)
	for _, c := range ft.Conversion.Cases {
		x, err := strconv.ParseFloat(strings.TrimSpace(c.Value), 64)
		if !assert.Check(t, cmp.Nil(err), "case %s: bad value %q", c.ID, c.Value) {
			continue
		}
		want, err := strconv.ParseFloat(strings.TrimSpace(c.Outcome), 64)
		if !assert.Check(t, cmp.Nil(err), "case %s: bad outcome %q", c.ID, c.Outcome) {
			continue
		}
		got, err := Convert(x, c.SrcUnit, c.DstUnit)
		if !assert.Check(t, cmp.Nil(err), "case %s: Convert(%v, %q, %q) error", c.ID, x, c.SrcUnit, c.DstUnit) {
			continue
		}
		// Tolerance: half a unit in the last significant figure of the
		// expected outcome, never tighter than 1e-9 relative.
		tol := 0.5 * math.Pow(10, float64(1-sigFigs(c.Outcome)))
		if tol < 1e-9 {
			tol = 1e-9
		}
		d := relDiff(got, want)
		assert.Check(t, d <= tol, "case %s: Convert(%v, %q, %q) = %v, want %v (rel diff %g > %g)",
			c.ID, x, c.SrcUnit, c.DstUnit, got, want, d, tol)
	}
	n := len(ft.Conversion.Cases)
	assert.Check(t, n >= 25, "only %d conversion cases found, expected the full suite", n)
}

func relDiff(got, want float64) float64 {
	if got == want {
		return 0
	}
	if want == 0 {
		return math.Abs(got)
	}
	return math.Abs((got - want) / want)
}

func TestQuantityArithmetic(t *testing.T) {
	ft := loadFunctionalTests(t)
	cases := append(append([]ftCase{}, ft.Multiplication.Cases...), ft.Division.Cases...)
	for _, c := range cases {
		u1 := mustParseT(t, c.U1)
		u2 := mustParseT(t, c.U2)
		resCode := c.URes
		if resCode == "" {
			resCode = "1" // u1/u2 comparable: the result is unity
		}
		res := mustParseT(t, resCode)
		v1, _ := strconv.ParseFloat(c.V1, 64)
		v2, _ := strconv.ParseFloat(c.V2, 64)
		vRes, _ := strconv.ParseFloat(c.VRes, 64)

		prod, err := u1.Mul(u2)
		assert.NilError(t, err, "case %s: Mul", c.ID)
		quo, err := u1.Div(u2)
		assert.NilError(t, err, "case %s: Div", c.ID)
		var got float64
		switch {
		case prod.Canonical().Commensurable(res.Canonical()):
			cv, err := NewConverterFromUnits(prod, res)
			assert.NilError(t, err, "case %s", c.ID)
			got, err = cv.Float64(v1 * v2)
			assert.NilError(t, err, "case %s", c.ID)
		case quo.Canonical().Commensurable(res.Canonical()):
			cv, err := NewConverterFromUnits(quo, res)
			assert.NilError(t, err, "case %s", c.ID)
			got, err = cv.Float64(v1 / v2)
			assert.NilError(t, err, "case %s", c.ID)
		default:
			assert.Check(t, false, "case %s: neither product nor quotient commensurable with %q", c.ID, c.URes)
			continue
		}
		// Expected values are significant-figure rounded (1.3 for 4/3)
		tol := 0.5 * math.Pow(10, float64(1-sigFigs(c.VRes)))
		if tol < 1e-9 {
			tol = 1e-9
		}
		d := relDiff(got, vRes)
		assert.Check(t, d <= tol, "case %s: got %v, want %v (rel diff %g)", c.ID, got, vRes, d)
	}
	n := len(ft.Multiplication.Cases) + len(ft.Division.Cases)
	assert.Check(t, n == 5, "%d multiplication/division cases found, expected 5", n)
}

func mustParseT(t *testing.T, code string) *Unit {
	t.Helper()
	u, err := caseSensitiveState.parse(code)
	assert.NilError(t, err, "Parse(%q)", code)
	return u
}

// TestExactRatFactors asserts big.Rat exactness against hand-computed rationals to verify accuracy.
func TestExactRatFactors(t *testing.T) {
	pi, ok := new(big.Rat).SetString("3.1415926535897932384626433832795028841971693993751058209749445923")
	assert.Assert(t, ok, "bad pi literal")
	cases := []struct {
		from, to string
		want     *big.Rat
	}{
		{"[in_i]", "m", big.NewRat(254, 10000)},
		{"[lb_av]", "g", big.NewRat(45359237, 100000)},
		{"deg", "rad", new(big.Rat).Mul(pi, big.NewRat(2, 360))},
		{"J", "kg.m2/s2", big.NewRat(1, 1)},
		{"10*-3", "1", big.NewRat(1, 1000)},
	}
	for _, c := range cases {
		cv, err := NewConverter(c.from, c.to)
		if !assert.Check(t, cmp.Nil(err), "NewConverter(%q, %q)", c.from, c.to) {
			continue
		}
		z, err := cv.Rat(new(big.Rat), big.NewRat(1, 1))
		if !assert.Check(t, cmp.Nil(err), "Rat error") {
			continue
		}
		assert.Check(t, z.Cmp(c.want) == 0, "1 %s -> %s: got %s, want exactly %s", c.from, c.to, z, c.want)
	}
}
