package mu

import (
	"errors"
	"math/big"
	"strings"
	"testing"

	"gotest.tools/v3/assert"
)

// magOf parses code and returns its exact canonical magnitude.
func magOf(t *testing.T, code string) *big.Rat {
	t.Helper()
	u := mustParseT(t, code)
	return u.can.mag.copy()
}

func TestParseLeftAssociativity(t *testing.T) {
	cases := []struct {
		a, b string // equivalent expressions
	}{
		{"s/4/m", "s/(4.m)"},
		{"[pi]/4.[mil_i]2", "([pi]/4).[mil_i]2"},
		{"/s", "1/s"},
		{"m/s2", "m.s-2"},
		{"cd/cm2/[pi]", "cd.cm-2/[pi]"},
		{"s.m-1", "s/m"},
		{"g.m.s-2.A-2", "g.m.C-2"},
		{"J", "N.m"},
		{"J", "kg.m2/s2"},
		{"mol/2.h", "mol.h/2"},
		{"10*-7.s", "s/10000000"},
	}
	for _, c := range cases {
		ua := mustParseT(t, c.a)
		ub := mustParseT(t, c.b)
		assert.Check(t, ua.can.equal(ub.can),
			"%q and %q: canonical forms differ (%v vs %v)", c.a, c.b, ua.can.mag.rat, ub.can.mag.rat)
	}
}

func TestParseSemantics(t *testing.T) {
	cases := []struct {
		code string
		mag  string // exact rational
	}{
		{"s/4/m", "1/4"},
		{"[pi]/4.[mil_i]2", ""}, // checked separately below
		{"10*3", "1000"},
		{"10^2", "100"},
		{"10*-7", "1/10000000"},
		{"10*+3", "1000"},
		{"4.[pi].10*-7.N/A2", ""}, // conformance checks the value
		{"mm[Hg].min/L", ""},
		{"", ""},
	}
	for _, c := range cases {
		if c.mag == "" {
			continue
		}
		want, _ := new(big.Rat).SetString(c.mag)
		got := magOf(t, c.code)
		assert.Check(t, got.Cmp(want) == 0, "mag(%q) = %s, want %s", c.code, got, want)
	}
	// [pi]/4.[mil_i]2 = ([pi]/4) * [mil_i]^2 exactly.
	pi := magOf(t, "[pi]")
	mil := magOf(t, "[mil_i]")
	want := new(big.Rat).Quo(pi, big.NewRat(4, 1))
	want.Mul(want, new(big.Rat).Mul(mil, mil))
	got := magOf(t, "[pi]/4.[mil_i]2")
	assert.Check(t, got.Cmp(want) == 0, "mag([pi]/4.[mil_i]2) = %s, want %s", got, want)
}

func TestParseAnnotations(t *testing.T) {
	cases := []struct {
		code string
		mag  string
	}{
		{"mg{total}", "1/1000"},
		{"{RBC}", "1"},
		{"1{c}", "1"},
		{"10*3{rbc}", "1000"},
		{"{a}.rad2{b}", "1"},
		{"/{tot}", "1"},
		{"mL/{hb}.m2", "1/1000000"}, // mL.m2
		{"Cel{body}", "1"},
	}
	for _, c := range cases {
		want, _ := new(big.Rat).SetString(c.mag)
		u, err := caseSensitiveState.parse(c.code)
		if !assert.Check(t, err == nil, "Parse(%q): %v", c.code, err) {
			continue
		}
		assert.Check(t, u.can.mag.cmp(rat{want}) == 0, "mag(%q) = %s, want %s", c.code, u.can.mag.rat, want)
	}
}

func TestParseErrors(t *testing.T) {
	cases := []struct {
		code string
		want error
	}{
		{"", ErrSyntax},
		{"m/", ErrSyntax},
		{"/", ErrSyntax},
		{".m", ErrSyntax},
		{"m.", ErrSyntax},
		{"m..s", ErrSyntax},
		{"zz", ErrUnknownUnit},
		{"[lb_av", ErrSyntax},  // unbalanced bracket
		{"(m", ErrSyntax},      // unbalanced paren
		{"m)", ErrSyntax},      // unbalanced paren
		{"{a", ErrSyntax},      // unterminated annotation
		{"m{a{b}}", ErrSyntax}, // nested annotation
		{"[a[b]]", ErrSyntax},  // nested bracket
		{"{a}rad2{b}", ErrSyntax},
		{"{|}1", ErrSyntax},
		{"g/12h", ErrSyntax},                 // factor must be followed by an operator
		{"ug(8.h)", ErrSyntax},               // '(' must follow an operator
		{"rad2{錠}", ErrSyntax},               // non-ASCII
		{"10+3/ul", ErrSyntax},               // "10" is a factor; '+' must follow an operator
		{"m200", ErrSyntax},                  // dimension exponent overflow
		{"m99999999999999999999", ErrSyntax}, // exponent out of range
		{"Cel2", ErrSpecialContext},
		{"Cel.m", ErrSpecialContext},
		{"m.Cel", ErrSpecialContext},
		{"/Cel", ErrSpecialContext},
		{"2Cel", ErrSyntax}, // factor must be followed by an operator
		// Invalid annotations
		{"m{a b}", ErrSyntax}, {"m{a\tb}", ErrSyntax}, {"m{a\x01b}", ErrSyntax}, {"m{ }", ErrSyntax},
	}
	for _, c := range cases {
		err := Validate(c.code)
		if !assert.Check(t, err != nil, "Validate(%q) = nil, want error wrapping %v", c.code, c.want) {
			continue
		}
		assert.Check(t, errors.Is(err, c.want), "Validate(%q) = %v, want error wrapping %v", c.code, err, c.want)
		var pe *ParseError
		if assert.Check(t, errors.As(err, &pe), "Validate(%q) = %v (%T), want a *ParseError", c.code, err, err) {
			assert.Check(t, pe.Code == c.code, "ParseError.Code = %q, want %q", pe.Code, c.code)
		}
	}
}

func TestParenDepth(t *testing.T) {
	flat := strings.TrimSuffix(strings.Repeat("(m/s).", maxParenDepth*3), ".")
	assert.NilError(t, Validate(flat), "flat expression of %d groups", maxParenDepth*3)

	nested := strings.Repeat("(", maxParenDepth) + "m" + strings.Repeat(")", maxParenDepth)
	assert.NilError(t, Validate(nested), "nesting to the cap")

	over := strings.Repeat("(", maxParenDepth+1) + "m" + strings.Repeat(")", maxParenDepth+1)
	assert.ErrorIs(t, Validate(over), ErrSyntax, "nesting past the cap")
}

func TestParseErrorMessage(t *testing.T) {
	_, err := caseSensitiveState.parse("kg.zz")
	want := `mu: "kg.zz": position 3: unknown unit "zz"`
	assert.Error(t, err, want)
}

// TestPrefixAtomDisjointness asserts the property the parser's no-backtracking lookup relies on: no atom code is also
// parseable as prefix + metric atom, and no code admits two different prefix splits.
func TestPrefixAtomDisjointness(t *testing.T) {
	tb := getTables()
	for _, a := range tb.list {
		if a.metric {
			for _, p := range tb.prefixes {
				if _, ok := tb.atoms[p.code+a.code]; ok {
					assert.Check(t, false, "collision: prefix %q + metric atom %q equals atom %q", p.code, a.code, p.code+a.code)
				}
			}
		}
		// At most one prefix split may exist for any atom code.
		splits := 0
		for _, p := range tb.prefixes {
			if len(p.code) >= len(a.code) {
				continue
			}
			if a.code[:len(p.code)] != p.code {
				continue
			}
			if rest, ok := tb.atoms[a.code[len(p.code):]]; ok && rest.metric {
				splits++
			}
		}
		assert.Check(t, splits <= 1, "atom %q admits %d prefix splits", a.code, splits)
	}
}
