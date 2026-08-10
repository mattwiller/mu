package mu

import (
	"math/big"
	"testing"

	"gotest.tools/v3/assert"
	"gotest.tools/v3/assert/cmp"
)

// TestCanonicalString pins the rendering rules, in particular that every denominator factor gets its own "/": UCUM
// operators are left-associative, so "g/m4.s" would mean g*s/m4.
func TestCanonicalString(t *testing.T) {
	cases := []struct {
		code string
		want string
		mag  string // exact magnitude, as a RatString
	}{
		{"1", "1", "1"},
		{"m", "m", "1"},
		{"kg", "g", "1000"},
		{"kg.m/s2", "m.g/s2", "1000"},
		{"Hz", "1/s", "1"},
		{"mm[Hg].min/L", "g/m4/s", "7999320000"},
		{"m3.kg-1.s-2", "m3/s2/g", "1/1000"},
		{"%", "1", "1/100"},
		// Exponents past a single digit: the renderer must not fall back to a
		// one-character encoding.
		{"m10", "m10", "1"},
		{"m-12", "1/m12", "1"},
		// Arbitrary units are named by their own code, after the base units.
		{"[IU]", "[iU]", "1"},
		{"[IU]/L", "[iU]/m3", "1000"},
		// A special unit canonicalizes to its defining unit.
		{"Cel", "K", "1"},
		{"[degF]", "K", "5/9"},
		{"B[W]", "m2.g/s3", "1000"},
	}
	for _, c := range cases {
		u, err := Parse(c.code)
		if !assert.Check(t, cmp.Nil(err), "Parse(%q): %v", c.code, err) {
			continue
		}
		can := u.Canonical()
		assert.Check(t, cmp.Equal(can.String(), c.want), "%q: canonical string", c.code)
		assert.Check(t, cmp.Equal(can.Magnitude().RatString(), c.mag), "%q: magnitude", c.code)
	}
}

// TestUnitExpanded pins the full computed form: the canonical expression with the magnitude written in front of it,
// which is what makes it mean the same thing as the unit it came from.
func TestUnitExpanded(t *testing.T) {
	cases := []struct{ code, want string }{
		{"m", "m"},
		{"kg", "1000.g"},
		{"kg.m/s2", "1000.m.g/s2"},
		{"[in_i]", "127/5000.m"},
		{"mm[Hg].min/L", "7999320000.g/m4/s"},
		// A dimensionless form is the magnitude alone, or "1" when there is
		// none to carry.
		{"1", "1"},
		{"%", "1/100"},
		{"10*-3", "1/1000"},
		{"[IU]/L", "1000.[iU]/m3"},
		// A special unit has no linear expansion: its canonical form describes
		// the function's defining unit, so it reports its own code instead.
		{"Cel", "Cel"},
		{"[degF]", "[degF]"},
		{"B[W]", "B[W]"},
	}
	for _, c := range cases {
		assert.Check(t, cmp.Equal(mustParseT(t, c.code).Expanded(), c.want), "%q: expanded", c.code)
	}

	// A computed unit expands off its canonical form, not its composed code.
	speed, err := mustParseT(t, "m").Div(mustParseT(t, "s"))
	assert.NilError(t, err)
	assert.Check(t, cmp.Equal(speed.Expanded(), "m/s"))
	km, err := mustParseT(t, "km").Pow(2)
	assert.NilError(t, err)
	assert.Check(t, cmp.Equal(km.Expanded(), "1000000.m2"))
}

// TestUnitExpandedRoundTrip asserts the contract behind Expanded over the whole table: the expansion of any unit
// parses, and converts 1:1 with the unit it came from — including the special units, whose expansion is their own code.
func TestUnitExpandedRoundTrip(t *testing.T) {
	one := big.NewRat(1, 1)
	for _, a := range getTables().list {
		u, err := caseSensitiveState.parse(a.code)
		if !assert.Check(t, cmp.Nil(err), "Parse(%q): %v", a.code, err) {
			continue
		}
		s := u.Expanded()
		if len(s) > maxCodeLength {
			// The parser's length limit, not the renderer's problem.
			continue
		}
		back, err := Parse(s)
		if !assert.Check(t, cmp.Nil(err), "%q: Parse(expanded %q): %v", a.code, s, err) {
			continue
		}
		if u.IsSpecial() {
			// A special unit expands to its own code, so it re-parses to the same unit
			assert.Check(t, cmp.Equal(s, a.code), "%q: special unit expanded to %q", a.code, s)
			assert.Check(t, back.Canonical().Equal(u.Canonical()), "%q: expanded %q is a different unit", a.code, s)
			continue
		}
		conv, err := NewConverterFromUnits(back, u)
		if !assert.Check(t, cmp.Nil(err), "%q: expanded %q is not convertible: %v", a.code, s, err) {
			continue
		}
		got, err := conv.Rat(new(big.Rat), one)
		if !assert.Check(t, cmp.Nil(err), "%q: convert %q: %v", a.code, s, err) {
			continue
		}
		assert.Check(t, got.Cmp(one) == 0, "%q: 1 %s -> %s = %s, want 1", a.code, s, a.code, got)
	}
}

// TestCanonicalRoundTrip asserts the canonical string of every atom re-parses to a commensurable unit with the same
// canonical string. This is what pins the "/"-per-denominator rule across the whole table.
func TestCanonicalRoundTrip(t *testing.T) {
	for _, a := range getTables().list {
		u, err := caseSensitiveState.parse(a.code)
		if !assert.Check(t, cmp.Nil(err), "Parse(%q): %v", a.code, err) {
			continue
		}
		s := u.Canonical().String()
		back, err := Parse(s)
		if !assert.Check(t, cmp.Nil(err), "%q: Parse(canonical %q): %v", a.code, s, err) {
			continue
		}
		assert.Check(t, u.Canonical().Commensurable(back.Canonical()),
			"%q: canonical %q is not commensurable with it", a.code, s)
		assert.Check(t, cmp.Equal(back.Canonical().String(), s),
			"%q: canonical %q does not render to itself", a.code, s)
	}
}

// TestCanonicalWideExponents pins two properties needed for every canonical form to re-parse: the exponent cap reaches
// the whole int8 range a Dimension holds, and a zero power cancels an arbitrary unit rather than leaving a
// zero-exponent term behind.
func TestCanonicalWideExponents(t *testing.T) {
	u := mustParseT(t, "A11.A20") // ampere^31, past the old cap of 30
	assert.Check(t, cmp.Equal(u.Canonical().String(), "C31/s31"))
	_, err := Parse(u.Canonical().String())
	assert.Check(t, cmp.Nil(err), "canonical form of A11.A20 does not parse")

	assert.Check(t, cmp.Nil(errOf(Parse("m127"))), "m127 is within int8")
	assert.Check(t, cmp.Nil(errOf(Parse("m-128"))), "m-128 is within int8")
	assert.Check(t, cmp.Equal(mustParseT(t, "m-128").Canonical().String(), "m-128"))
	assert.Check(t, cmp.Equal(mustParseT(t, "Bq128").Canonical().String(), "s-128"))
	assert.Check(t, cmp.Equal(mustParseT(t, "1/m128").Canonical().String(), "m-128"))
	// The mirror image is unrepresentable: "/m-128" is m^+128, past int8.
	assert.Check(t, cmp.ErrorIs(errOf(Parse("/m-128")), ErrSyntax), "/m-128 is m^+128")
	// "m/Bq128" is m.s^+128 — likewise unrepresentable
	assert.Check(t, cmp.ErrorIs(errOf(Parse("m/Bq128")), ErrSyntax), "m/Bq128 is m.s^+128")
	assert.Check(t, cmp.Nil(errOf(Parse("s-128"))), "the -128 rendering parses")
	assert.Check(t, cmp.ErrorIs(errOf(Parse("m128")), ErrSyntax), "m128 overflows int8")
	assert.Check(t, cmp.ErrorIs(errOf(Parse("m-129")), ErrSyntax), "m-129 is past the cap")
	// Sign-first parsing keeps intermediates in range
	assert.Check(t, cmp.Equal(mustParseT(t, "m127/s127/m127").Canonical().String(), "1/s127"))

	zero := mustParseT(t, "[AU]0")
	assert.Check(t, !zero.IsArbitrary(), "[AU]0 kept a zero-exponent arbitrary term")
	assert.Check(t, cmp.Equal(zero.Canonical().String(), "1"))
	ok, err := Commensurable("[AU]0", "1")
	assert.Check(t, cmp.Nil(err))
	assert.Check(t, ok, "[AU]0 is dimensionless unity")
}

func errOf(_ *Unit, err error) error { return err }

// TestCanonicalEquality separates identity from commensurability: metre and kilometre are commensurable but not equal,
// metre and second are neither.
func TestCanonicalEquality(t *testing.T) {
	m := mustParseT(t, "m").Canonical()
	km := mustParseT(t, "km").Canonical()
	m2 := mustParseT(t, "1000.mm").Canonical()
	s := mustParseT(t, "s").Canonical()
	iu := mustParseT(t, "[IU]").Canonical()

	assert.Check(t, m.Commensurable(km) && !m.Equal(km), "m vs km")
	assert.Check(t, m.Equal(m2), "m vs 1000.mm: same canonical form")
	assert.Check(t, !m.Commensurable(s), "m vs s")
	assert.Check(t, !m.Commensurable(iu), "m vs [IU]: arbitrary terms differ")
	assert.Check(t, iu.Commensurable(mustParseT(t, "[iU]").Canonical()), "[IU] vs [iU]")
}

// TestCanonicalInspectors covers the flag and magnitude accessors, including that Magnitude hands out a copy of the
// shared value.
func TestCanonicalInspectors(t *testing.T) {
	cel := mustParseT(t, "Cel").Canonical()
	assert.Check(t, cel.IsSpecial())
	assert.Check(t, !cel.IsArbitrary())
	assert.Check(t, cmp.Equal(cel.Dimension(), Dimension{v: [7]int8{0, 0, 0, 0, 1, 0, 0}}))

	iu := mustParseT(t, "[IU]/L").Canonical()
	assert.Check(t, iu.IsArbitrary())
	assert.Check(t, !iu.IsSpecial())
	assert.Check(t, cmp.DeepEqual(iu.ArbitraryUnits(), []string{"[iU]"}))
	assert.Check(t, cmp.Nil(cel.ArbitraryUnits()))

	kg := mustParseT(t, "kg").Canonical()
	assert.Check(t, cmp.Equal(kg.Float64(), 1000.0))
	kg.Magnitude().SetInt64(-1)
	assert.Check(t, cmp.Equal(kg.Magnitude().Cmp(big.NewRat(1000, 1)), 0),
		"Magnitude returned the shared *big.Rat")
}

// TestUnitInspectors covers the accessors on *Unit itself.
func TestUnitInspectors(t *testing.T) {
	u := mustParseT(t, "kg.m/s2")
	assert.Check(t, cmp.Equal(u.String(), "kg.m/s2"))
	assert.Check(t, cmp.Equal(u.Dimension(), Dimension{v: [7]int8{1, -2, 1, 0, 0, 0, 0}}))
	assert.Check(t, !u.IsSpecial())
	assert.Check(t, !u.IsArbitrary())
	assert.Check(t, mustParseT(t, "[pH]").IsSpecial())
	assert.Check(t, mustParseT(t, "[arb'U]").IsArbitrary())
}

// TestRatOneFastPath pins the value-1 fast path in rat arithmetic: a computed (not pointer-shared) 1 must still behave
// exactly.
func TestRatOneFastPath(t *testing.T) {
	// kg/g and s2/s2 reduce through a computed (not pointer-shared) 1 partway
	// through the parse.
	cases := []struct{ code, want string }{
		{"kg/kg", "1"},
		{"kg/kg.m", "m"},
		{"s2/s2", "1"},
		{"m.kg/kg/m", "1"},
	}
	for _, c := range cases {
		got := mustParseT(t, c.code).Canonical()
		want := mustParseT(t, c.want).Canonical()
		assert.Check(t, got.Equal(want), "%q: canonical = %s, want %s", c.code, got, want)
	}
}

// TestZeroValueUnit asserts the inspection API is total: a caller-constructed zero Unit reports empty rather than
// panicking.
func TestZeroValueUnit(t *testing.T) {
	var u Unit
	assert.Check(t, cmp.Equal(u.String(), ""))
	assert.Check(t, cmp.Equal(u.Expanded(), ""))
	assert.Check(t, cmp.Equal(u.Dimension(), Dimension{}))
	assert.Check(t, !u.IsSpecial())
	assert.Check(t, !u.IsArbitrary())

	c := u.Canonical()
	assert.Check(t, cmp.Nil(c.Magnitude()))
	assert.Check(t, cmp.Equal(c.Float64(), 0.0))
	assert.Check(t, cmp.Equal(c.String(), "1"))
	assert.Check(t, cmp.Nil(c.ArbitraryUnits()))
	assert.Check(t, c.Equal(new(Unit).Canonical()))
	assert.Check(t, !c.Equal(mustParseT(t, "1").Canonical()), "zero Unit is not unity")
}
