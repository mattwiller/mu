//go:build !ucumgen

package mu

import (
	"math/big"
	"strconv"
	"strings"
	"sync"
)

// getTables returns the shared tables, loading the generated data on first use. It panics if that data is malformed:
// that is a build-time defect in a file we ship, not a runtime condition.
var getTables = sync.OnceValue(loadTables)

// loadTables materializes the generated tables into the runtime dataSet: every atom already carries its canonical form,
// so the only arithmetic left is parsing the big.Rat string literals. The atoms live in one contiguous backing array,
// with the maps and list holding pointers into it.
func loadTables() *dataSet {
	t := &dataSet{
		release:    xmlRelease{Version: genVersion, Revision: genRevision},
		prefixes:   make([]prefix, len(genPrefixes)),
		prefixesCI: make([]int, len(genPrefixesCI)),
		atoms:      make(map[string]*atom, len(genAtoms)),
		atomsCI:    make(map[string]*atom, len(genAtoms)),
		arbCodes:   genArbCodes[:],
	}

	for i := range genPrefixes {
		gp := &genPrefixes[i]
		v, ok := new(big.Rat).SetString(gp.val)
		if !ok {
			panic("mu: prefix " + strconv.Quote(gp.code) + ": bad generated value " + strconv.Quote(gp.val))
		}
		t.prefixes[i] = prefix{
			code:        gp.code,
			ci:          gp.ci,
			value:       v,
			names:       gp.names,
			printSymbol: gp.printSymbol,
		}
	}
	for i, idx := range genPrefixesCI {
		t.prefixesCI[i] = int(idx)
	}

	backing := make([]atom, len(genAtoms))
	t.list = make([]*atom, len(genAtoms))
	for i := range genAtoms {
		ga := &genAtoms[i]
		a := &backing[i]
		*a = atom{
			code:        ga.code,
			ci:          ga.ci,
			metric:      ga.metric,
			base:        ga.base,
			arbID:       ga.arbID,
			names:       ga.names,
			printSymbol: ga.printSymbol,
			property:    ga.property,
			class:       ga.class,
			dim:         ga.dim,
			def:         ga.def,
			valueStr:    ga.valueStr,
			fnName:      ga.fnName,
			fnValueStr:  ga.fnValueStr,
			fnUnit:      ga.fnUnit,
		}
		mag, ok := new(big.Rat).SetString(ga.mag)
		if !ok {
			panic("mu: unit " + strconv.Quote(ga.code) + ": bad generated magnitude " + strconv.Quote(ga.mag))
		}
		a.can = canonical{mag: rat{mag}, dim: Dimension{v: ga.canDim}, arb: ga.arb}
		if ga.fnName != "" {
			// special.go is handwritten and stays the source of truth for the
			// functions; the generated data carries only the name.
			fn := specialFuncs[ga.fnName]
			if fn == nil {
				panic("mu: special unit " + strconv.Quote(ga.code) + ": unknown function " + strconv.Quote(ga.fnName))
			}
			a.sp = fn
			a.can.sp = fn
		}
		t.atoms[a.code] = a
		if a.ci != "" {
			// First registration wins
			key := strings.ToUpper(a.ci)
			if t.atomsCI[key] == nil {
				t.atomsCI[key] = a
			}
		}
		t.list[i] = a
	}
	return t
}

// freshTables backs BenchmarkTableInit, which must measure the load rather than the OnceValue memoization.
func freshTables() *dataSet { return loadTables() }

// lookupAtom returns the atom's canonical form; the generated tables are fully resolved at generation time.
func (t *dataSet) lookupAtom(a *atom) canonical { return a.can }
