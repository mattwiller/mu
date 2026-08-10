package mu

import (
	"math/big"
	"slices"
	"strings"
	"sync"
)

// Version and Revision identify the UCUM release the embedded tables were created from.
const (
	Version  = "2.2"
	Revision = "2024-06-17"
)

// Definition is a unit's defining expression exactly as the UCUM tables write it, before reduction: Value/Unit for an
// ordinary unit (newton is Value "1", Unit "kg.m/s2"), or Function/FunctionValue/FunctionUnit for a special one (degree
// Fahrenheit is Function "degF", FunctionValue "5", FunctionUnit "K/9").
//
// These are UCUM source text, not canonical form; parse them with [Parse], or use [Unit.Canonical] for the reduced form.
type Definition struct {
	Value string
	Unit  string

	Function      string
	FunctionValue string
	FunctionUnit  string
}

// UnitInfo is the UCUM table entry for a single unit atom. Tables are immutable and shared, so every UnitInfo handed
// out is a copy.
type UnitInfo struct {
	Code   string // case-sensitive code, e.g. "Cel"
	CodeCI string // case-insensitive code, e.g. "CEL"

	Names       []string // one or more; a few units carry two, e.g. gon/grade
	PrintSymbol string   // human-readable symbol, empty when the tables omit it
	Property    string   // quantity measured, e.g. "force"
	Class       string   // e.g. "si", "clinical"; empty for base units

	IsBase      bool // one of the seven UCUM base units
	IsMetric    bool // may take a metric prefix
	IsSpecial   bool // defined by a function rather than a ratio
	IsArbitrary bool // not commensurable with anything but itself

	Dim       string    // base units only: the UCUM dim letter, e.g. "L"
	Dimension Dimension // the atom's canonical dimension

	Definition Definition
}

// PrefixInfo is the UCUM table entry for a metric prefix.
type PrefixInfo struct {
	Code        string   // case-sensitive code, e.g. "k"
	CodeCI      string   // case-insensitive code, e.g. "K"
	Names       []string // a fresh copy, safe to modify
	PrintSymbol string
	Value       *big.Rat // exact; a fresh copy, safe to modify
}

// LookupUnit returns the table entry for a unit atom in this mode's alphabet, with no cross-alphabet fallback:
// [CaseSensitive] rejects "CEL", [CaseInsensitive] rejects "Cel".
//
// code must be a bare atom code, without prefix; CaseSensitive.LookupUnit("kg") reports false. Use
// [CaseMode.LookupPrefix] for prefixes, or [CaseMode.Parse] for a full expression.
func (m CaseMode) LookupUnit(code string) (UnitInfo, bool) {
	t := getTables()
	var a *atom
	if m.state().isCaseInsensitive {
		a = t.atomsCI[strings.ToUpper(code)]
	} else {
		a = t.atoms[code]
	}
	if a == nil {
		return UnitInfo{}, false
	}
	return unitInfo(a), true
}

// LookupUnit returns the table entry for a unit atom, matched case-sensitively; shorthand for CaseSensitive.LookupUnit.
func LookupUnit(code string) (UnitInfo, bool) {
	return CaseSensitive.LookupUnit(code)
}

// LookupPrefix returns the table entry for a metric prefix, matched in this mode with the same rules as LookupUnit.
func (m CaseMode) LookupPrefix(code string) (PrefixInfo, bool) {
	t := getTables()
	if m.state().isCaseInsensitive {
		up := strings.ToUpper(code)
		for i := range t.prefixes {
			if t.prefixes[i].ci == up {
				return prefixInfo(&t.prefixes[i]), true
			}
		}
		return PrefixInfo{}, false
	}
	for i := range t.prefixes {
		if t.prefixes[i].code == code {
			return prefixInfo(&t.prefixes[i]), true
		}
	}
	return PrefixInfo{}, false
}

// LookupPrefix returns the table entry for a metric prefix, matched case-sensitively; it is shorthand for
// CaseSensitive.LookupPrefix.
func LookupPrefix(code string) (PrefixInfo, bool) {
	return CaseSensitive.LookupPrefix(code)
}

// Units returns every unit atom in the embedded tables, in UCUM's declared order: the seven base units first, then the
// derived, special and arbitrary units.
func Units() []UnitInfo {
	out := slices.Clone(unitInfos())
	for i := range out {
		out[i].Names = slices.Clone(out[i].Names)
	}
	return out
}

// Prefixes returns every metric prefix in the embedded tables, ordered by descending magnitude from yotta to yocto.
func Prefixes() []PrefixInfo {
	out := slices.Clone(prefixInfos())
	for i := range out {
		out[i].Names = slices.Clone(out[i].Names)
		out[i].Value = new(big.Rat).Set(out[i].Value)
	}
	return out
}

// unitInfos and prefixInfos build the snapshots once. Units and Prefixes are inspection APIs, not hot paths, but they
// are cheap enough to call in a loop this way.
var unitInfos = sync.OnceValue(func() []UnitInfo {
	t := getTables()
	out := make([]UnitInfo, 0, len(t.list))
	for _, a := range t.list {
		out = append(out, unitInfo(a))
	}
	return out
})

var prefixInfos = sync.OnceValue(func() []PrefixInfo {
	t := getTables()
	// t.prefixes is sorted longest-code-first, which is what symbol lookup
	// needs and not what a caller reading the table wants.
	ps := make([]*prefix, len(t.prefixes))
	for i := range t.prefixes {
		ps[i] = &t.prefixes[i]
	}
	slices.SortFunc(ps, func(a, b *prefix) int { return b.value.Cmp(a.value) })
	out := make([]PrefixInfo, 0, len(ps))
	for _, p := range ps {
		out = append(out, prefixInfo(p))
	}
	return out
})

func unitInfo(a *atom) UnitInfo {
	return UnitInfo{
		Code:        a.code,
		CodeCI:      a.ci,
		Names:       slices.Clone(a.names),
		PrintSymbol: a.printSymbol,
		Property:    a.property,
		Class:       a.class,
		IsBase:      a.base >= 0,
		IsMetric:    a.metric,
		IsSpecial:   a.fnName != "",
		IsArbitrary: a.arbID >= 0,
		Dim:         a.dim,
		Dimension:   a.can.dim,
		Definition: Definition{
			Value:         a.valueStr,
			Unit:          a.def,
			Function:      a.fnName,
			FunctionValue: a.fnValueStr,
			FunctionUnit:  a.fnUnit,
		},
	}
}

func prefixInfo(p *prefix) PrefixInfo {
	return PrefixInfo{
		Code:        p.code,
		CodeCI:      p.ci,
		Names:       slices.Clone(p.names),
		PrintSymbol: p.printSymbol,
		Value:       new(big.Rat).Set(p.value),
	}
}
