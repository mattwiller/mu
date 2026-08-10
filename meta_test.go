package mu

import (
	"math/big"
	"testing"

	"gotest.tools/v3/assert"
	"gotest.tools/v3/assert/cmp"
)

// TestVersionMatchesData pins the exported constants to the embedded tables, so dropping in a new ucum-essence.xml
// without updating them fails CI.
func TestVersionMatchesData(t *testing.T) {
	tb := getTables()
	assert.Check(t, cmp.Equal(Version, tb.release.Version))
	assert.Check(t, cmp.Equal(Revision, tb.release.Revision))
}

// TestUnitInfoAllAtoms asserts every atom carries the metadata the UCUM data promises. A future release that drops a
// field fails here rather than handing callers empty strings.
func TestUnitInfoAllAtoms(t *testing.T) {
	infos := Units()
	assert.Assert(t, cmp.Equal(len(infos), 312))
	bases, symbols := 0, 0
	for _, i := range infos {
		assert.Check(t, i.Code != "", "atom with empty code")
		assert.Check(t, i.CodeCI != "", "atom %q: empty case-insensitive code", i.Code)
		assert.Check(t, len(i.Names) > 0, "atom %q: no name", i.Code)
		assert.Check(t, i.Property != "", "atom %q: no property", i.Code)
		assert.Check(t, i.IsBase == (i.Class == ""), "atom %q: class %q, IsBase %v", i.Code, i.Class, i.IsBase)
		assert.Check(t, i.IsBase == (i.Dim != ""), "atom %q: dim %q, IsBase %v", i.Code, i.Dim, i.IsBase)
		if i.IsBase {
			bases++
		}
		if i.PrintSymbol != "" {
			symbols++
		}
	}
	assert.Check(t, cmp.Equal(bases, 7))
	// 111 of the 305 units declare no printSymbol; the rest, and all 7 base
	// units, do.
	assert.Check(t, cmp.Equal(symbols, 201))
	// Base units come first, in document order.
	for i := 0; i < 7; i++ {
		assert.Check(t, infos[i].IsBase, "atom %d (%q) is not a base unit", i, infos[i].Code)
	}
}

// TestUnitInfoFields spot-checks the shapes that the byte-level decoder has to get right: multiple names, markup and
// entities in print symbols, an absent print symbol, and both flavours of definition.
func TestUnitInfoFields(t *testing.T) {
	cases := []struct {
		code    string
		names   []string
		symbol  string
		prop    string
		class   string
		def     Definition
		metric  bool
		special bool
		arb     bool
		base    bool
	}{
		{
			code: "m", names: []string{"meter"}, symbol: "m", prop: "length",
			metric: true, base: true,
		},
		{
			code: "N", names: []string{"newton"}, symbol: "N", prop: "force", class: "si",
			def: Definition{Value: "1", Unit: "kg.m/s2"}, metric: true,
		},
		// Two <name> elements.
		{
			code: "gon", names: []string{"gon", "grade"}, symbol: "g", prop: "plane angle",
			class: "iso1000", def: Definition{Value: "0.9", Unit: "deg"},
		},
		// Markup mixed with text: a<sub>t</sub>.
		{
			code: "a_t", names: []string{"tropical year"}, symbol: "at", prop: "time",
			class: "iso1000", def: Definition{Value: "365.24219", Unit: "d"},
		},
		// Nested markup and an entity: <i>&#949;<sub><r>0</r></sub></i>.
		{
			code: "[eps_0]", names: []string{"permittivity of vacuum"}, symbol: "ε0",
			prop: "electric permittivity", class: "const",
			def: Definition{Value: "8.854187817e-12", Unit: "F/m"}, metric: true,
		},
		// A special unit: the ratio value is absent, the function fields carry
		// the definition.
		{
			code: "[degF]", names: []string{"degree Fahrenheit"}, symbol: "°F",
			prop: "temperature", class: "heat",
			def:     Definition{Unit: "degf(5 K/9)", Function: "degF", FunctionValue: "5", FunctionUnit: "K/9"},
			special: true,
		},
		// One of the 111 units with no print symbol.
		{
			code: "[sin_i]", names: []string{"square inch"}, prop: "area", class: "intcust",
			def: Definition{Value: "1", Unit: "[in_i]2"},
		},
		{
			code: "[IU]", names: []string{"international unit"}, symbol: "i.U.",
			prop: "arbitrary", class: "chemical", def: Definition{Value: "1", Unit: "[iU]"},
			metric: true, arb: true,
		},
	}
	for _, c := range cases {
		i, ok := LookupUnit(c.code)
		if !assert.Check(t, ok, "LookupUnit(%q)", c.code) {
			continue
		}
		assert.Check(t, cmp.DeepEqual(i.Names, c.names), "%q: names", c.code)
		assert.Check(t, cmp.Equal(i.PrintSymbol, c.symbol), "%q: printSymbol", c.code)
		assert.Check(t, cmp.Equal(i.Property, c.prop), "%q: property", c.code)
		assert.Check(t, cmp.Equal(i.Class, c.class), "%q: class", c.code)
		assert.Check(t, cmp.Equal(i.Definition, c.def), "%q: definition", c.code)
		assert.Check(t, cmp.Equal(i.IsMetric, c.metric), "%q: IsMetric", c.code)
		assert.Check(t, cmp.Equal(i.IsSpecial, c.special), "%q: IsSpecial", c.code)
		assert.Check(t, cmp.Equal(i.IsArbitrary, c.arb), "%q: IsArbitrary", c.code)
		assert.Check(t, cmp.Equal(i.IsBase, c.base), "%q: IsBase", c.code)
	}
}

// TestLookupUnitMatching pins the resolution rule: each mode matches its own alphabet only, with no prefix stripping.
func TestLookupUnitMatching(t *testing.T) {
	csCases := []struct {
		in   string
		want string // "" means not found
	}{
		{"Cel", "Cel"},
		{"CEL", ""}, // case-insensitive code: not in the c/s alphabet
		{"cel", ""},
		{"m", "m"},
		{"M", ""},    // "M" is only the c/i code for metre
		{"kg", ""},   // prefixed: not an atom
		{"nope", ""}, // unknown
		{"", ""},     // empty
		{"[in_i]", "[in_i]"},
	}
	for _, c := range csCases {
		i, ok := CaseSensitive.LookupUnit(c.in)
		if c.want == "" {
			assert.Check(t, !ok, "CaseSensitive.LookupUnit(%q): want miss, got %q", c.in, i.Code)
			continue
		}
		if !assert.Check(t, ok, "CaseSensitive.LookupUnit(%q): want %q, got miss", c.in, c.want) {
			continue
		}
		assert.Check(t, cmp.Equal(i.Code, c.want), "CaseSensitive.LookupUnit(%q)", c.in)
	}

	ciCases := []struct {
		in   string
		want string
	}{
		{"CEL", "Cel"},
		{"cel", "Cel"}, // any casing of the c/i code
		{"Cel", "Cel"}, // the c/s code is also a casing of the c/i code
		{"M", "m"},     // "M" is the c/i code for metre
		{"Pa", ""},     // pascal's c/i code is "PAL"; "Pa" is c/s only
		{"PAL", "Pa"},
		{"KG", ""}, // prefixed: not an atom
		{"[IN_I]", "[in_i]"},
	}
	for _, c := range ciCases {
		i, ok := CaseInsensitive.LookupUnit(c.in)
		if c.want == "" {
			assert.Check(t, !ok, "CaseInsensitive.LookupUnit(%q): want miss, got %q", c.in, i.Code)
			continue
		}
		if !assert.Check(t, ok, "CaseInsensitive.LookupUnit(%q): want %q, got miss", c.in, c.want) {
			continue
		}
		assert.Check(t, cmp.Equal(i.Code, c.want), "CaseInsensitive.LookupUnit(%q)", c.in)
	}
}

// TestPrefixes asserts the prefix table is complete, ordered by descending magnitude, and carries its metadata.
func TestPrefixes(t *testing.T) {
	ps := Prefixes()
	assert.Assert(t, cmp.Equal(len(ps), 24))
	for i := 1; i < len(ps); i++ {
		assert.Check(t, ps[i-1].Value.Cmp(ps[i].Value) > 0,
			"prefixes not in descending order at %d: %q then %q", i, ps[i-1].Code, ps[i].Code)
	}
	for _, p := range ps {
		assert.Check(t, p.Code != "" && p.CodeCI != "" && p.PrintSymbol != "" && len(p.Names) > 0,
			"prefix %q: incomplete metadata", p.Code)
	}
	k, ok := LookupPrefix("k")
	assert.Assert(t, ok)
	assert.Check(t, cmp.DeepEqual(k.Names, []string{"kilo"}))
	assert.Check(t, cmp.Equal(k.CodeCI, "K"))
	assert.Check(t, cmp.Equal(k.Value.Cmp(big.NewRat(1000, 1)), 0), "kilo = %v", k.Value)

	ci, ok := CaseInsensitive.LookupPrefix("DA") // case-insensitive code for deka
	assert.Assert(t, ok)
	assert.Check(t, cmp.Equal(ci.Code, "da"))

	_, ok = LookupPrefix("DA")
	assert.Check(t, !ok, "case-sensitive LookupPrefix(DA): want miss")

	// Case-insensitive matching is casing-blind: "da", "DA" and "Da" all hit.
	_, ok = CaseInsensitive.LookupPrefix("da")
	assert.Check(t, ok, "CaseInsensitive.LookupPrefix(da): want deka")

	_, ok = LookupPrefix("nope")
	assert.Check(t, !ok)
}

// TestMetaSnapshotsIsolated asserts callers cannot reach into the shared tables through the values they are handed.
func TestMetaSnapshotsIsolated(t *testing.T) {
	us := Units()
	us[0] = UnitInfo{Code: "clobbered"}
	assert.Check(t, cmp.Equal(Units()[0].Code, "m"), "Units() returned a shared slice")

	ps := Prefixes()
	ps[0].Value.SetInt64(-1)
	assert.Check(t, cmp.Equal(Prefixes()[0].Value.Cmp(big.NewRat(-1, 1)), 1),
		"Prefixes() returned a shared *big.Rat")

	k, _ := LookupPrefix("k")
	k.Value.SetInt64(-1)
	k2, _ := LookupPrefix("k")
	assert.Check(t, cmp.Equal(k2.Value.Cmp(big.NewRat(1000, 1)), 0),
		"LookupPrefix returned a shared *big.Rat")

	i, _ := LookupUnit("N")
	i.Names[0] = "MUTATED"
	j, _ := LookupUnit("N")
	assert.Check(t, cmp.Equal(j.Names[0], "newton"), "LookupUnit returned a shared Names slice")

	us = Units()
	for idx := range us {
		if us[idx].Code == "N" {
			us[idx].Names[0] = "MUTATED"
		}
	}
	for _, u := range Units() {
		if u.Code == "N" {
			assert.Check(t, cmp.Equal(u.Names[0], "newton"), "Units() returned a shared Names slice")
		}
	}

	k, _ = LookupPrefix("k")
	k.Names[0] = "MUTATED"
	k2, _ = LookupPrefix("k")
	assert.Check(t, cmp.Equal(k2.Names[0], "kilo"), "LookupPrefix returned a shared Names slice")

	ps = Prefixes()
	ps[0].Names[0] = "MUTATED"
	assert.Check(t, cmp.Equal(Prefixes()[0].Names[0], "yotta"), "Prefixes() returned a shared Names slice")
}
