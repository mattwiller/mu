package mu

import (
	"strings"
	"testing"
	"time"

	"gotest.tools/v3/assert"
)

// fuzzIterBudget bounds the wall time of one fuzz iteration.
const fuzzIterBudget = time.Second

// FuzzParse asserts the parser never panics, that any accepted input re-parses to an identical canonical form, and that
// the canonical form's own rendering parses back to that same form. Every seed runs in both case-sensitivity variants,
// mutated along with the code, so the case-insensitive lookup path gets the same invariants — including that its
// case-sensitive canonical rendering survives the round trip there too.
func FuzzParse(f *testing.F) {
	seeds := []string{
		"m", "kg", "[lb_av]", "kg.m/s2", "4.[pi].10*-7.N/A2", "s/4/m", "/s",
		"[pi]/4.[mil_i]2", "cd/cm2/[pi]", "Cel", "[degF]", "dB", "B[W]",
		"B[10.nV]", "[m/s2/Hz^(1/2)]", "mg{total}", "{RBC}", "1{c}",
		"10*-3/ul", "umol/2.h", "[iU]/mL", "[IU]", "[hp_X]", "[hp'_X]",
		"g/(8.h)", "10.L/(min.m2)", "cm[H2O]/(s.m)", "m/", "", "/m", "{",
		"[", "(", "}", "]", ")", "m{a{b}}", "10+3", "m2", "m-2", "mm[Hg]",
		"%[slope]", "Cel2", "Cel.m", "/Cel", "2Cel", "mol/2.h", "mL/{hb}.m2",
		// Case-insensitive spellings: the CODE alphabet, mixed casings, and
		// the codes that mean different units in the two variants.
		"KG", "CEL", "KPAL", "[LB_AV]", "MCEL", "10*-3/UL", "[IU]/D",
		"B[10.NV]", "kPaL", "Km.MM/S2", "MM[HG]", "Pa", "a", "t", "u",
		// Magnitudes near the 2048-bit budget: 10^128 is about 426 bits, so
		// four of them stay under it and five cross it.
		"10*128", "10*128.10*128.10*128.10*128", "10*128.10*128.10*128.10*128.10*128",
	}
	for _, s := range seeds {
		f.Add(s, false)
		f.Add(s, true)
	}
	f.Fuzz(func(t *testing.T, code string, ci bool) {
		start := time.Now()
		defer func() {
			assert.Assert(t, time.Since(start) < fuzzIterBudget,
				"Parse(%q, ci=%v) took %v, over the iteration budget",
				code, ci, time.Since(start))
		}()
		s := caseSensitiveState
		if ci {
			s = caseInsensitiveState
		}
		u, err := s.parse(code)
		if err != nil {
			return
		}
		u2, err := s.parse(u.code)
		assert.NilError(t, err, "Parse(%q, ci=%v) succeeded but re-parse failed", code, ci)
		assert.Assert(t, u.can.equal(u2.can), "Parse(%q, ci=%v): canonical form not stable across re-parse", code, ci)

		// The canonical rendering must be valid UCUM naming the same units:
		// commensurable, and idempotent under a second reduction.
		c := u.Canonical().String()
		back, err := s.parse(c)
		assert.NilError(t, err, "Parse(%q, ci=%v): canonical %q does not parse", code, ci, c)
		assert.Assert(t, u.Canonical().Commensurable(back.Canonical()),
			"Parse(%q, ci=%v): canonical %q is not commensurable with it", code, ci, c)
		assert.Assert(t, back.Canonical().String() == c,
			"Parse(%q, ci=%v): canonical %q renders to %q", code, ci, c, back.Canonical().String())

		// The expansion carries the magnitude as well, so it does not merely
		// name commensurable units: it parses back to an identical form.
		if e := u.Expanded(); len(e) <= maxCodeLength {
			ex, err := s.parse(e)
			assert.NilError(t, err, "Parse(%q, ci=%v): expanded %q does not parse", code, ci, e)
			assert.Assert(t, u.Canonical().Equal(ex.Canonical()),
				"Parse(%q, ci=%v): expanded %q is a different unit", code, ci, e)
		}

		// The case-sensitive spelling that unit algebra composes from names
		// the same unit.
		csU, err := caseSensitiveState.parse(u.cs)
		assert.NilError(t, err, "Parse(%q, ci=%v): case-sensitive spelling %q does not parse", code, ci, u.cs)
		assert.Assert(t, u.can.equal(csU.can),
			"Parse(%q, ci=%v): case-sensitive spelling %q is a different unit", code, ci, u.cs)
	})
}

// FuzzAlgebra asserts that whatever Mul, Div, Pow and FromCanonical produce is UCUM that parses back to the canonical
// form of the unit, except for a dimension overflow (see algebra.go) or a code past the length limit, which Mul, Div,
// Pow and FromCanonical all refuse outright (ErrComplexity). Operands parsed case-insensitively compose to codes that
// parse case-sensitively too.
func FuzzAlgebra(f *testing.F) {
	pairs := []struct {
		a, b string
		n    int
	}{
		{"m", "m", 2}, {"m", "s", -1}, {"kg", "m/s2", 3}, {"m/s", "s", 0},
		{"4", "[pi]", 2}, {"10*3", "10*-3", 5}, {"[IU]", "L", -2},
		{"mg{total}", "dL", 1}, {"B[10.nV]", "m", 2}, {"/s", "m", 3},
		{"m2", "m-2", 64}, {"g/(8.h)", "min", -3}, {"1", "m", 128},
		{"Cel", "m", 1}, {"[degF]", "K", 2}, {"%[slope]", "deg", 1},
		{"b2", "m", -32},
		// Magnitudes near the 2048-bit budget: 10^128 is about 426 bits, so
		// the product stays under while the fifth power crosses it.
		{"10*128", "10*128", 5}, {"10*128", "m", 128},
	}
	for _, p := range pairs {
		f.Add(p.a, p.b, p.n)
	}
	f.Fuzz(func(t *testing.T, a, b string, n int) {
		start := time.Now()
		defer func() {
			assert.Assert(t, time.Since(start) < fuzzIterBudget,
				"%q.op(%q, %d) took %v, over the iteration budget",
				a, b, n, time.Since(start))
		}()
		ua, err := Parse(a)
		if err != nil {
			return
		}
		ub, err := Parse(b)
		if err != nil {
			return
		}
		prod, perr := ua.Mul(ub)
		quo, qerr := ua.Div(ub)
		pow, powErr := ua.Pow(n)
		can, cerr := FromCanonical(ua.Canonical())

		// A special unit is the only reason a well-formed pair is refused
		if ua.IsSpecial() || ub.IsSpecial() {
			assert.Assert(t, perr != nil && qerr != nil, "special operand accepted")
			assert.Assert(t, powErr != nil || !ua.IsSpecial(), "special operand accepted by Pow")
			assert.Assert(t, cerr != nil || !ua.IsSpecial(), "special canonical accepted")
		}

		check := func(r *Unit) {
			if r == nil {
				return
			}
			assert.Assert(t, len(r.String()) <= maxCodeLength, "%q.op(%q) = %q exceeds the parser's length limit", a, b, r)
			back, err := Parse(r.String())
			if err != nil {
				assert.Assert(t, strings.Contains(err.Error(), dimOverflowMsg),
					"%q.op(%q) = %q, which does not parse: %v", a, b, r, err)
				return
			}
			assert.Assert(t, back.Canonical().Equal(r.Canonical()),
				"%q.op(%q) = %q, which parses to a different unit", a, b, r)
		}
		for _, r := range []*Unit{prod, quo, pow, can} {
			check(r)
		}

		// Mixed modes: a case-insensitive operand on either side.
		mixed := func(x, y *Unit) {
			p, _ := x.Mul(y)
			check(p)
			q, _ := x.Div(y)
			check(q)
		}
		if ia, err := CaseInsensitive.Parse(a); err == nil {
			mixed(ia, ub)
		}
		if ib, err := CaseInsensitive.Parse(b); err == nil {
			mixed(ua, ib)
		}
	})
}
