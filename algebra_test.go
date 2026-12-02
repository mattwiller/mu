package mu

import (
	"errors"
	"math/big"
	"strings"
	"testing"

	"gotest.tools/v3/assert"
	"gotest.tools/v3/assert/cmp"
)

func TestAlgebraCodes(t *testing.T) {
	cases := []struct {
		name string
		op   func(t *testing.T) *Unit
		want string // the code of the result
		same string // an expression with the same canonical form
	}{
		{"m.m", func(t *testing.T) *Unit { return mul(t, "m", "m") }, "m2", "m2"},
		{"kg.m", func(t *testing.T) *Unit { return mul(t, "kg", "m") }, "kg.m", "kg.m"},
		{"m/s", func(t *testing.T) *Unit { return div(t, "m", "s") }, "m/s", "m/s"},
		{"cancel", func(t *testing.T) *Unit { return mustMul(t, div(t, "m", "s"), mustParseT(t, "s")) }, "m", "m"},
		{"pow2", func(t *testing.T) *Unit { return pow(t, "m", 2) }, "m2", "m2"},
		{"pow on exponent", func(t *testing.T) *Unit { return pow(t, "m2", 2) }, "m4", "m4"},
		{"pow negative", func(t *testing.T) *Unit { return pow(t, "s", -1) }, "1/s", "/s"},
		{"pow zero", func(t *testing.T) *Unit { return pow(t, "kg.m/s2", 0) }, "1", "1"},
		{"ten power", func(t *testing.T) *Unit { return pow(t, "10*3", 2) }, "10*6", "10*6"},
		{"factor", func(t *testing.T) *Unit { return pow(t, "4", 2) }, "4.4", "16"},
		{"bracketed atom", func(t *testing.T) *Unit { return mul(t, "[in_i]", "[in_i]") }, "[in_i]2", "[in_i]2"},
		{"annotation is opaque", func(t *testing.T) *Unit { return mul(t, "mg{creat}", "L") }, "mg{creat}.L", "mg.L"},
		{"compound is opaque", func(t *testing.T) *Unit { return mul(t, "kg.m/s2", "s") }, "kg.m/s2.s", "kg.m/s"},
		{"compound divisor", func(t *testing.T) *Unit { return div(t, "m", "kg.m/s2") }, "m/(kg.m/s2)", "s2/kg"},
		{"compound power", func(t *testing.T) *Unit { return pow(t, "kg.m/s2", 2) }, "kg.m/s2.(kg.m/s2)", "kg2.m2/s4"},
		{"leading slash", func(t *testing.T) *Unit { return mul(t, "/s", "m") }, "(/s).m", "m/s"},
		{"arbitrary cancels", func(t *testing.T) *Unit { return div(t, "[IU]", "[IU]") }, "1", "1"},
		{"arbitrary composes", func(t *testing.T) *Unit { return div(t, "[IU]", "L") }, "[IU]/L", "[IU]/L"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := c.op(t)
			assert.Equal(t, got.String(), c.want)
			assert.Check(t, got.Canonical().Equal(mustParseT(t, c.same).Canonical()),
				"canonical of %q is %s (mag %s), want that of %q",
				got, got.Canonical(), got.Canonical().Magnitude(), c.same)
			// The composed code has to be a UCUM expression that means what
			// the composed unit means.
			back, err := Parse(got.String())
			assert.NilError(t, err, "reparse %q", got)
			assert.Check(t, back.Canonical().Equal(got.Canonical()),
				"%q does not parse back to its own canonical form", got)
		})
	}
}

// TestAlgebraQuantities drives the arithmetic the way a quantity model would: compose the units, then convert the
// composed result into the unit the caller wants to report it in.
func TestAlgebraQuantities(t *testing.T) {
	cases := []struct {
		v1   float64
		u1   string
		op   string
		v2   float64
		u2   string
		want float64
		unit string
	}{
		{4, "m", "*", 3, "m", 12, "m2"},
		{12, "m", "/", 3, "s", 4, "m/s"},
		{2, "kg", "*", 3, "m/s2", 6, "N"},
		{100, "cm", "*", 2, "m", 2, "m2"},
		{1, "mol", "/", 2, "L", 500, "mol/m3"},
	}
	for _, c := range cases {
		u1, u2 := mustParseT(t, c.u1), mustParseT(t, c.u2)
		var res *Unit
		var err error
		var val float64
		if c.op == "*" {
			res, err = u1.Mul(u2)
			val = c.v1 * c.v2
		} else {
			res, err = u1.Div(u2)
			val = c.v1 / c.v2
		}
		assert.NilError(t, err, "%s %s %s", c.u1, c.op, c.u2)
		conv, err := NewConverterFromUnits(res, mustParseT(t, c.unit))
		assert.NilError(t, err, "converter %s -> %s", res, c.unit)
		got, err := conv.Float64(val)
		assert.NilError(t, err)
		assert.Check(t, relDiff(got, c.want) < 1e-12,
			"%v %s %s %v %s = %v %s, want %v", c.v1, c.u1, c.op, c.v2, c.u2, got, res, c.want)
	}
}

// TestAlgebraSpecialRejected covers UCUM's rule that a special unit stands alone: it cannot be combined with anything
// or raised to a power.
func TestAlgebraSpecialRejected(t *testing.T) {
	cel := mustParseT(t, "Cel")
	m := mustParseT(t, "m")
	for _, c := range []struct {
		name string
		f    func() (*Unit, error)
	}{
		{"special left", func() (*Unit, error) { return cel.Mul(m) }},
		{"special right", func() (*Unit, error) { return m.Mul(cel) }},
		{"special divisor", func() (*Unit, error) { return m.Div(cel) }},
		{"special dividend", func() (*Unit, error) { return cel.Div(m) }},
		{"special pow", func() (*Unit, error) { return cel.Pow(2) }},
		{"special pow one", func() (*Unit, error) { return cel.Pow(1) }},
		{"special pow zero", func() (*Unit, error) { return cel.Pow(0) }},
		{"special canonical", func() (*Unit, error) { return FromCanonical(cel.Canonical()) }},
	} {
		t.Run(c.name, func(t *testing.T) {
			u, err := c.f()
			assert.Check(t, cmp.Nil(u))
			assert.ErrorIs(t, err, ErrSpecialContext)
		})
	}
}

func TestAlgebraBadOperands(t *testing.T) {
	m := mustParseT(t, "m")
	zero := &Unit{}
	for _, c := range []struct {
		name string
		f    func() (*Unit, error)
	}{
		{"nil right", func() (*Unit, error) { return m.Mul(nil) }},
		{"nil left", func() (*Unit, error) { return (*Unit)(nil).Mul(m) }},
		{"nil divisor", func() (*Unit, error) { return m.Div(nil) }},
		{"nil pow", func() (*Unit, error) { return (*Unit)(nil).Pow(2) }},
		{"zero right", func() (*Unit, error) { return m.Mul(zero) }},
		{"zero left", func() (*Unit, error) { return zero.Div(m) }},
		{"zero pow", func() (*Unit, error) { return zero.Pow(2) }},
		{"zero canonical", func() (*Unit, error) { return FromCanonical(Canonical{}) }},
	} {
		t.Run(c.name, func(t *testing.T) {
			u, err := c.f()
			assert.Check(t, cmp.Nil(u))
			assert.Check(t, err != nil, "want an error")
		})
	}
}

func TestAlgebraOverflow(t *testing.T) {
	m := mustParseT(t, "m")
	big1, err := m.Pow(100)
	assert.NilError(t, err)
	assert.Equal(t, big1.String(), "m100")

	_, err = big1.Mul(big1)
	assert.ErrorIs(t, err, ErrSyntax)

	_, err = m.Pow(200)
	assert.ErrorIs(t, err, ErrSyntax)

	_, err = m.Pow(129)
	assert.ErrorIs(t, err, ErrSyntax)

	// A dimensionless base cannot overflow a dimension, so the exponent is
	// carried by splitting it across factors the parser will accept
	ten := mustParseT(t, "10*3")
	u, err := ten.Pow(128)
	assert.NilError(t, err)
	back, err := Parse(u.String())
	assert.NilError(t, err, "reparse %q", u)
	assert.Check(t, back.Canonical().Equal(u.Canonical()))
}

func TestAlgebraMinExponent(t *testing.T) {
	m := mustParseT(t, "m")

	p, err := m.Pow(-128)
	assert.NilError(t, err)
	assert.Equal(t, p.String(), "1/m127/m")

	// The same exponent reached by composition rather than Pow
	q, err := pow(t, "m", -64).Mul(pow(t, "m", -64))
	assert.NilError(t, err)
	assert.Equal(t, q.String(), "1/m127/m")

	for _, u := range []*Unit{p, q} {
		back, err := Parse(u.String())
		assert.NilError(t, err, "reparse %q", u)
		assert.Check(t, back.Canonical().Equal(u.Canonical()), "%q changed", u)
		assert.Equal(t, u.Canonical().String(), "m-128")
		assert.Equal(t, u.Expanded(), "m-128")
	}
}

// TestAlgebraDenominatorDimProduct pins a denominator whose dimension exponent is the product of the symbol's exponent
// and the atom's own dimension: ar^64 is m^128 by composition, so its inverse lands exactly on -128. The are's modest
// magnitude (100 m²) keeps 100^64 within the magnitude budget.
func TestAlgebraDenominatorDimProduct(t *testing.T) {
	u := pow(t, "ar", -64)
	assert.Equal(t, u.String(), "1/ar64")
	back, err := Parse(u.String())
	assert.NilError(t, err, "reparse %q", u)
	assert.Check(t, back.Canonical().Equal(u.Canonical()), "%q changed", u)
	assert.Equal(t, u.Canonical().String(), "m-128")
}

func TestAlgebraOverflowOnInversion(t *testing.T) {
	_, err := mustParseT(t, "m").Div(mustParseT(t, "s-128"))
	assert.ErrorIs(t, err, ErrSyntax, "m/s-128 is m.s^+128")

	_, err = mustParseT(t, "m").Div(mustParseT(t, "[AU]-128"))
	assert.ErrorIs(t, err, ErrSyntax, "m/[AU]-128 inverts the arbitrary exponent")

	// The same overflow on summing equal arbitrary-unit exponents.
	_, err = mustParseT(t, "[AU]64").Mul(mustParseT(t, "[AU]64"))
	assert.ErrorIs(t, err, ErrSyntax, "[AU]64.[AU]64 is [AU]^+128")

	// And on inverting a parenthesized denominator term.
	_, err = Parse("m/(s-128)")
	assert.ErrorIs(t, err, ErrSyntax, "m/(s-128) is m.s^+128")
}

func TestAlgebraComplexityBudget(t *testing.T) {
	big := mustParseT(t, "10*128") // magnitude ~400 bits

	four, err := big.Pow(4) // about ~1700 bits, just under
	assert.NilError(t, err)
	_, err = four.Mul(big)
	assert.ErrorIs(t, err, ErrComplexity)
	_, err = big.Pow(5)
	assert.ErrorIs(t, err, ErrComplexity)
	_, err = Parse("10*128.10*128.10*128.10*128.10*128")
	assert.ErrorIs(t, err, ErrComplexity)

	// Distinct annotations stack as separate factors, so the composed code
	// outgrows the parser's length limit while dim and magnitude stay small.
	long := func(s string) *Unit { return mustParseT(t, "m{"+strings.Repeat(s, 64)+"}") }
	u, err := long("a").Mul(long("b"))
	assert.NilError(t, err)
	u, err = u.Mul(long("c"))
	assert.NilError(t, err)
	_, err = u.Mul(long("d"))
	assert.ErrorIs(t, err, ErrComplexity)
}

func TestFromCanonical(t *testing.T) {
	for _, code := range []string{"m", "kg", "m/s", "[in_i]", "deg", "mm[Hg].min/L", "1", "[IU]/L", "10*-3"} {
		t.Run(code, func(t *testing.T) {
			u := mustParseT(t, code)
			r, err := FromCanonical(u.Canonical())
			assert.NilError(t, err)
			assert.Check(t, r.Canonical().Equal(u.Canonical()), "canonical changed")

			// The rebuilt code carries the magnitude, so it parses back to the
			// same canonical form rather than to the bare base units
			back, err := Parse(r.String())
			assert.NilError(t, err, "reparse %q", r)
			assert.Check(t, back.Canonical().Equal(u.Canonical()), "%q lost the magnitude", r)

			// Converts 1:1 with the unit it came from
			conv, err := NewConverterFromUnits(r, u)
			assert.NilError(t, err)
			got, err := conv.Rat(new(big.Rat), big.NewRat(1, 1))
			assert.NilError(t, err)
			assert.Check(t, got.Cmp(big.NewRat(1, 1)) == 0, "1 %s -> %s = %s, want 1", r, u, got)
		})
	}
}

func TestFromCanonicalCode(t *testing.T) {
	kg, err := FromCanonical(mustParseT(t, "kg").Canonical())
	assert.NilError(t, err)
	assert.Equal(t, kg.String(), "1000.g")

	in, err := FromCanonical(mustParseT(t, "[in_i]").Canonical())
	assert.NilError(t, err)
	assert.Equal(t, in.String(), "127/5000.m")

	// A dimensionless form drops the base expression entirely
	milli, err := FromCanonical(mustParseT(t, "10*-3").Canonical())
	assert.NilError(t, err)
	assert.Equal(t, milli.String(), "1/1000")
}

// TestFromCanonicalTooLong: a magnitude with more digits than the parser accepts is refused rather than handed out as a
// code that does not re-parse.
func TestFromCanonicalTooLong(t *testing.T) {
	u := mustParseT(t, "10*100.10*100.10*100")
	r, err := FromCanonical(u.Canonical())
	assert.Assert(t, r == nil)
	assert.Assert(t, errors.Is(err, ErrComplexity), "err = %v", err)
	assert.Equal(t, err.Error(), "mu: expression too complex: canonical code exceeded maximum size (255)")
}

// TestAlgebraMixedModes: composing units parsed case-insensitively yields a case-sensitive code that Parse reads back.
func TestAlgebraMixedModes(t *testing.T) {
	ci := func(code string) *Unit {
		t.Helper()
		u, err := CaseInsensitive.Parse(code)
		assert.NilError(t, err, "CaseInsensitive.Parse(%q)", code)
		return u
	}
	must := func(u *Unit, err error) *Unit {
		t.Helper()
		assert.NilError(t, err)
		return u
	}
	cases := []struct {
		got  *Unit
		want string
	}{
		{must(mustParseT(t, "kPa").Mul(ci("M"))), "kPa.m"},
		{must(ci("KG").Mul(ci("M"))), "kg.m"},
		{must(ci("KPAL").Div(ci("[LB_AV]"))), "kPa/[lb_av]"},
		{must(ci("M2").Pow(2)), "m4"},
		{must(ci("MG{TOTAL}").Mul(mustParseT(t, "s"))), "mg{TOTAL}.s"},
	}
	for _, c := range cases {
		assert.Equal(t, c.got.String(), c.want)
		back, err := Parse(c.got.String())
		assert.NilError(t, err, "reparse %q", c.got)
		assert.Check(t, back.Canonical().Equal(c.got.Canonical()), "%q parses to a different unit", c.got)
	}

	assert.Equal(t, ci("CEL").Expanded(), "Cel")
}

// TestAlgebraOperandsUnchanged guards the shared factorization: composing must not mutate either operand, including
// when a unit is composed with itself.
func TestAlgebraOperandsUnchanged(t *testing.T) {
	a, err := mustParseT(t, "m").Div(mustParseT(t, "s"))
	assert.NilError(t, err)

	sq, err := a.Mul(a)
	assert.NilError(t, err)
	assert.Equal(t, sq.String(), "m2/s2")
	assert.Equal(t, a.String(), "m/s", "operand code changed")

	again, err := a.Mul(mustParseT(t, "s"))
	assert.NilError(t, err)
	assert.Equal(t, again.String(), "m")
	assert.Equal(t, a.String(), "m/s", "operand code changed")
	assert.Check(t, a.Canonical().Equal(mustParseT(t, "m/s").Canonical()))
}

func mul(t *testing.T, a, b string) *Unit { return mustMul(t, mustParseT(t, a), mustParseT(t, b)) }

func mustMul(t *testing.T, a, b *Unit) *Unit {
	t.Helper()
	u, err := a.Mul(b)
	assert.NilError(t, err, "%s.Mul(%s)", a, b)
	return u
}

func div(t *testing.T, a, b string) *Unit {
	t.Helper()
	u, err := mustParseT(t, a).Div(mustParseT(t, b))
	assert.NilError(t, err, "%s.Div(%s)", a, b)
	return u
}

func pow(t *testing.T, a string, n int) *Unit {
	t.Helper()
	u, err := mustParseT(t, a).Pow(n)
	assert.NilError(t, err, "%s.Pow(%d)", a, n)
	return u
}
