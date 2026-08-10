package mu

import (
	"math/big"
	"strings"
)

//go:generate go run -tags ucumgen ./cmd/ucumgen -o tables_gen.go

// xmlRelease identifies the UCUM release the tables were cut from.
type xmlRelease struct {
	Version  string
	Revision string
}

// prefix is a UCUM metric prefix (e.g. k = 1e3).
type prefix struct {
	code  string
	ci    string // case-insensitive code (XML CODE attribute), upper-cased
	value *big.Rat

	names       []string
	printSymbol string
}

// atomState tracks canonical resolution during the table build. The states live in gen.go: only the ucumgen build
// resolves anything, so in shipped builds (generated tables, fully resolved at generation time) state never leaves
// zero.
type atomState uint8

// atom is one UCUM unit atom (base unit, ratio unit, special unit or arbitrary unit). can holds its resolved canonical
// form; tables are immutable after init, so can is never mutated afterwards.
type atom struct {
	code   string
	ci     string // case-insensitive code (XML CODE attribute)
	metric bool

	base  int8  // base dimension index, or -1
	arbID int32 // arbitrary-unit id, or -1

	// Display metadata. printSymbol is empty for the 111 units that declare
	// none; class is empty for base units.
	names       []string
	printSymbol string
	property    string
	class       string
	dim         string // base units only: the UCUM dim letter

	// Raw definition. The string forms ship in the generated tables (the
	// metadata API exposes them); the *big.Rat forms are consumed only by the
	// generator's resolution pass and stay nil in shipped builds.
	def        string   // <value>/@Unit expression (ratio and arbitrary atoms)
	value      *big.Rat // <value>/@value literal
	valueStr   string   // that literal as written
	fnName     string   // special atoms: <function>/@name
	fnValue    *big.Rat // special atoms: <function>/@value
	fnValueStr string   // that literal as written
	fnUnit     string   // special atoms: <function>/@Unit expression

	sp    *specialFunc // non-nil for special atoms
	can   canonical
	state atomState // generator-only: zero in shipped builds
}

// dataSet is the single, immutable set of UCUM prefix/atom tables. It is built once — resolved from the embedded XML
// under the ucumgen tag (gen.go), otherwise loaded from the generated tables (tables.go) — and never mutated
// afterwards, which makes every read path lock-free.
type dataSet struct {
	release    xmlRelease
	prefixes   []prefix // sorted by code length, longest first
	prefixesCI []int    // indexes into prefixes, sorted by ci length, longest first
	atoms      map[string]*atom
	atomsCI    map[string]*atom // keyed by strings.ToUpper(ci)
	list       []*atom          // all atoms in document order (bases first)
	arbCodes   []string         // atom code of each arbitrary-unit id
}

// lookupSymbol resolves a unit symbol (without exponent) atom-first, prefix-second. When prefixed, the remainder must
// be a metric atom; the longest matching prefix wins. ci selects the case-sensitive or case-insensitive alphabet; the
// two never mix within one expression.
func (t *dataSet) lookupSymbol(sym string, ci bool) (a *atom, p *prefix) {
	if ci {
		return t.lookupSymbolCI(sym)
	}
	if a := t.atoms[sym]; a != nil {
		return a, nil
	}
	for i := range t.prefixes {
		pr := &t.prefixes[i]
		if !strings.HasPrefix(sym, pr.code) {
			continue
		}
		if a := t.atoms[sym[len(pr.code):]]; a != nil && a.metric {
			return a, pr
		}
	}
	return nil, nil
}

// lookupSymbolCI is the case-insensitive variant of lookupSymbol. Any casing of a CODE attribute resolves to the same
// unit.
func (t *dataSet) lookupSymbolCI(sym string) (a *atom, p *prefix) {
	up := strings.ToUpper(sym)
	if a := t.atomsCI[up]; a != nil {
		return a, nil
	}
	for _, i := range t.prefixesCI {
		pr := &t.prefixes[i]
		if pr.ci == "" || !strings.HasPrefix(up, pr.ci) {
			continue
		}
		if a := t.atomsCI[up[len(pr.ci):]]; a != nil && a.metric {
			return a, pr
		}
	}
	return nil, nil
}
