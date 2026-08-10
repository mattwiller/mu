package mu

import (
	"errors"
	"strings"
	"testing"

	"gotest.tools/v3/assert"
	"gotest.tools/v3/assert/cmp"
)

// mustParseCI parses code in the case-insensitive variant.
func mustParseCI(t *testing.T, code string) *Unit {
	t.Helper()
	u, err := caseInsensitiveState.parse(code)
	assert.NilError(t, err, "CaseInsensitive.Parse(%q)", code)
	return u
}

// The case-insensitive codes (the XML CODE attributes) are a separate UCUM variant: CaseInsensitive matches them in any
// casing, and every casing resolves to the same unit.
func TestCaseInsensitiveAtoms(t *testing.T) {
	cases := [][]string{ // each row's variants are all equivalent to the first
		{"Cel", "cel", "CEL", "cEl"},
		{"km", "KM", "kM", "Km"},
		{"kPa", "KPAL", "kpal", "KPal"}, // pascal's case-insensitive code is PAL
		{"[lb_av]", "[LB_AV]", "[Lb_Av]"},
		{"[iU]", "[iu]", "[IU]", "[Iu]"},
		{"[degF]", "[degf]", "[DEGF]", "[DegF]"},
		{"mCel", "MCEL", "mcel", "mcEl"}, // prefixed special
		{"[beth'U]", "[BETH'U]"},         // the official suite's one CI-only code
	}
	for _, c := range cases {
		want := mustParseT(t, c[0])
		for _, v := range c[1:] {
			got := mustParseCI(t, v)
			assert.Check(t, got.can.equal(want.can),
				"%q and %q: canonical forms differ (%v vs %v)",
				c[0], v, want.can.mag.rat, got.can.mag.rat)
		}
	}
}

// CaseSensitive — the variant the package-level functions use, and the one FHIR requires — accepts the case-sensitive
// codes only. Codes that exist only in the case-insensitive alphabet are rejected, as is any mixture of the two
// alphabets in one expression.
func TestCaseSensitiveRejects(t *testing.T) {
	for _, code := range []string{
		"Kg",       // there is no case-sensitive prefix "K"
		"M",        // meter's case-insensitive code
		"cM",       // centimeter
		"pa",       // CI: pico-ampere; CS "a" (year) is non-metric
		"cel",      // no case-sensitive atom "cel"
		"CEL",      // Celsius's case-insensitive code
		"KPAL",     // kPa's case-insensitive code
		"[BETH'U]", // the case-sensitive code is [beth'U]
		"kg.M",     // mixes CS "kg" with CI "M" in one expression
		"KG.[LB_AV]",
	} {
		_, err := Parse(code)
		assert.Check(t, errors.Is(err, ErrUnknownUnit),
			"Parse(%q): got %v, want ErrUnknownUnit", code, err)
	}
}

// A code that parses in both variants can name a different unit in each; the modes never borrow from one another.
func TestCaseModesDisambiguate(t *testing.T) {
	// Case-sensitively "MCel" is mega-Celsius (M is the mega prefix); the
	// case-insensitive reading is milli-Celsius (M = milli, CEL = Celsius).
	cs := mustParseT(t, "MCel").can.spP
	assert.Check(t, cs != nil && cs.RatString() == "1000000",
		"CS MCel: prefix factor %v, want 1000000 (mega)", cs)
	ci := mustParseCI(t, "MCel").can.spP
	assert.Check(t, ci != nil && ci.RatString() == "1/1000",
		"CI MCel: prefix factor %v, want 1/1000 (milli)", ci)
	// "Pa" case-sensitively is the pascal; case-insensitively it is P + A,
	// pico-ampere.
	assert.Check(t, magOf(t, "Pa").RatString() == "1000",
		"CS Pa: want magnitude 1000 (pascal)")
	assert.Check(t, mustParseCI(t, "Pa").can.mag.rat.RatString() == "1/1000000000000",
		"CI Pa: want magnitude 1e-12 (pico-ampere)")
}

func TestCaseInsensitiveConvert(t *testing.T) {
	got, err := CaseInsensitive.Convert(100, "CEL", "[DEGF]")
	assert.NilError(t, err, "CaseInsensitive.Convert(100, CEL, [DEGF])")
	assert.Check(t, got == 212, "100 CEL in [DEGF] = %v, want 212", got)
	want, err := Convert(1, "kg", "[lb_av]")
	assert.NilError(t, err, "Convert(1, kg, [lb_av])")
	got, err = CaseInsensitive.Convert(1, "KG", "[LB_AV]")
	assert.NilError(t, err, "CaseInsensitive.Convert(1, KG, [LB_AV])")
	assert.Check(t, got == want, "kg->[lb_av] = %v but KG->[LB_AV] = %v", want, got)
	// The case-sensitive default rejects the same pair.
	_, err = Convert(100, "CEL", "[DEGF]")
	assert.Check(t, errors.Is(err, ErrUnknownUnit),
		"Convert(100, CEL, [DEGF]): got %v, want ErrUnknownUnit", err)
}

func TestCaseInsensitiveValidate(t *testing.T) {
	assert.Check(t, CaseInsensitive.Validate("cel") == nil,
		"CaseInsensitive.Validate(cel) returned an unexpected error")
	err := CaseInsensitive.Validate("xyz")
	assert.Check(t, errors.Is(err, ErrUnknownUnit),
		"CaseInsensitive.Validate(xyz): got %v, want ErrUnknownUnit", err)
	assert.Check(t, Validate("cel") != nil,
		"Validate(cel): want an error in the case-sensitive variant")
}

// The modes cache separately: a case-insensitive hit must never satisfy a case-sensitive lookup of the same string, or
// vice versa.
func TestCaseModeCachesSeparate(t *testing.T) {
	_, err := CaseInsensitive.Parse("CEL")
	assert.NilError(t, err)
	_, err = Parse("CEL")
	assert.Check(t, errors.Is(err, ErrUnknownUnit),
		"Parse(CEL) after CaseInsensitive.Parse: got %v, want ErrUnknownUnit", err)
	_, err = CaseInsensitive.NewConverter("KG", "G")
	assert.NilError(t, err)
	_, err = NewConverter("KG", "G")
	assert.Check(t, errors.Is(err, ErrUnknownUnit),
		"NewConverter(KG, G) after CI conversion: got %v, want ErrUnknownUnit", err)
}

// The zero CaseMode value resolves to the case-sensitive singleton, so a CaseMode is usable without initialization and
// copies share the same caches.
func TestCaseModeZeroValue(t *testing.T) {
	var zero CaseMode
	_, err := zero.Parse("kg")
	assert.NilError(t, err)
	_, err = zero.Parse("KG")
	assert.Check(t, errors.Is(err, ErrUnknownUnit),
		"zero CaseMode Parse(KG): got %v, want ErrUnknownUnit", err)
	got, err := zero.Convert(1, "kg", "g")
	assert.NilError(t, err)
	assert.Equal(t, got, 1000.0)

	copied := CaseInsensitive
	_, err = copied.Parse("KG")
	assert.NilError(t, err, "a copied CaseInsensitive CaseMode must keep its variant")
}

// altCase returns code with alternating upper and lower case, a spelling that is generally neither the case-sensitive
// nor the case-insensitive code.
func altCase(code string) string {
	b := []byte(strings.ToLower(code))
	for i := 0; i < len(b); i += 2 {
		b[i] = byte(strings.ToUpper(string(b[i]))[0])
	}
	return string(b)
}

// TestCaseInsensitiveTable sweeps the whole UCUM table: every atom, and every prefix + metric atom pair, must parse in
// the case-insensitive variant to exactly the canonical form its case-sensitive spelling produces.
func TestCaseInsensitiveTable(t *testing.T) {
	tb := getTables()
	for _, a := range tb.list {
		// If a future UCUM release omits a case-insensitive code, that atom
		// becomes unreachable in CaseInsensitive and this sweep needs revisiting.
		if !assert.Check(t, a.ci != "", "atom %q declares no case-insensitive code", a.code) {
			continue
		}
		cs, err := caseSensitiveState.parse(a.code)
		if !assert.Check(t, cmp.Nil(err), "Parse(%q): %v", a.code, err) {
			continue
		}
		for _, v := range []string{a.ci, strings.ToLower(a.ci), strings.ToUpper(a.ci), altCase(a.ci)} {
			ci, err := caseInsensitiveState.parse(v)
			if !assert.Check(t, cmp.Nil(err), "CaseInsensitive.Parse(%q) (atom %q): %v", v, a.code, err) {
				continue
			}
			assert.Check(t, ci.can.equal(cs.can),
				"atom %q: case-insensitive %q has a different canonical form (%v vs %v)",
				a.code, v, cs.can.mag.rat, ci.can.mag.rat)
		}
	}

	pairs := 0
	for i := range tb.prefixes {
		pr := &tb.prefixes[i]
		if !assert.Check(t, pr.ci != "", "prefix %q declares no case-insensitive code", pr.code) {
			continue
		}
		for _, a := range tb.list {
			if !a.metric || a.ci == "" {
				continue
			}
			cs, err := caseSensitiveState.parse(pr.code + a.code)
			if !assert.Check(t, cmp.Nil(err), "Parse(%q): %v", pr.code+a.code, err) {
				continue
			}
			ci, err := caseInsensitiveState.parse(pr.ci + a.ci)
			if !assert.Check(t, cmp.Nil(err), "CaseInsensitive.Parse(%q): %v", pr.ci+a.ci, err) {
				continue
			}
			assert.Check(t, ci.can.equal(cs.can),
				"%q and case-insensitive %q have different canonical forms (%v vs %v)",
				pr.code+a.code, pr.ci+a.ci, cs.can.mag.rat, ci.can.mag.rat)
			pairs++
		}
	}
	// Guard against the sweep silently covering nothing: 24 prefixes x 96
	// metric atoms.
	assert.Check(t, pairs == 2304, "swept %d prefixed pairs, want 2304", pairs)
}

// The only case-insensitive collisions allowed are aliases with identical canonical forms (l/L, [iU]/[IU]); this guards
// against a real conflict.
func TestCaseInsensitiveCollisions(t *testing.T) {
	tab := getTables()
	for i, a := range tab.list {
		if a.ci == "" {
			continue
		}
		for _, b := range tab.list[i+1:] {
			if b.ci == "" || !strings.EqualFold(a.ci, b.ci) {
				continue
			}
			assert.Check(t, a.can.equal(b.can),
				"case-insensitive collision %q (%q) vs %q (%q): canonical forms differ",
				a.code, a.ci, b.code, b.ci)
		}
	}
}
