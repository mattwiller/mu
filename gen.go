//go:build ucumgen

// This file holds the UCUM table build pipeline — decode the embedded XML (data.go), construct prefixes and atoms,
// resolve every atom to its canonical form — plus the emitter that writes the resolved tables as static Go source. It
// compiles only under the ucumgen tag, when building the generator (cmd/ucumgen); shipped builds load tables_gen.go
// instead.
package mu

import (
	"bytes"
	"fmt"
	"go/format"
	"io"
	"math/big"
	"slices"
	"strconv"
	"strings"
	"sync"
)

const (
	atomUnresolved atomState = iota
	atomResolving
	atomResolved
)

// getTables returns the shared tables, building them on first use. It panics if the embedded data is malformed: that is
// a build-time defect in a file we ship, not a runtime condition.
var getTables = sync.OnceValue(buildTables)

// buildTables decodes the embedded ucum-essence.xml and resolves every atom to its canonical form. It panics on any
// malformed data.
func buildTables() *dataSet {
	rel, rawP, rawB, rawU := decodeTables()
	t := &dataSet{
		release: rel,
		atoms:   make(map[string]*atom, len(rawU)+len(rawB)),
		atomsCI: make(map[string]*atom, len(rawU)+len(rawB)),
	}

	for _, rp := range rawP {
		v, ok := new(big.Rat).SetString(rp.Value.Value)
		if !ok {
			panic("mu: prefix " + strconv.Quote(rp.Code) + ": bad value " + strconv.Quote(rp.Value.Value))
		}
		// Store the CI code upper-cased, matching the atomsCI key convention,
		// so case-insensitive lookup never has to case-fold per candidate.
		t.prefixes = append(t.prefixes, prefix{
			code:        rp.Code,
			ci:          strings.ToUpper(rp.CodeCI),
			value:       v,
			names:       rp.Meta.Names,
			printSymbol: rp.Meta.PrintSymbol,
		})
	}
	slices.SortFunc(t.prefixes, func(a, b prefix) int {
		return len(b.code) - len(a.code)
	})
	for i := range t.prefixes {
		t.prefixesCI = append(t.prefixesCI, i)
	}
	slices.SortFunc(t.prefixesCI, func(a, b int) int {
		return len(t.prefixes[b].ci) - len(t.prefixes[a].ci)
	})

	seen := make(map[string]bool, len(rawU)+len(rawB))
	add := func(a *atom) {
		if seen[a.code] {
			panic("mu: duplicate atom code " + strconv.Quote(a.code))
		}
		seen[a.code] = true
		t.atoms[a.code] = a
		if a.ci != "" {
			// First registration wins
			key := strings.ToUpper(a.ci)
			if t.atomsCI[key] == nil {
				t.atomsCI[key] = a
			}
		}
		t.list = append(t.list, a)
	}

	for _, rb := range rawB {
		dim, ok := dimIndex(rb.Dim)
		if !ok {
			panic("mu: base unit " + strconv.Quote(rb.Code) + ": bad dim " + strconv.Quote(rb.Dim))
		}
		a := &atom{
			code:        rb.Code,
			ci:          rb.CodeCI,
			metric:      true,
			base:        int8(dim),
			arbID:       -1,
			names:       rb.Meta.Names,
			printSymbol: rb.Meta.PrintSymbol,
			property:    rb.Meta.Property,
			dim:         rb.Dim,
		}
		a.can = identity()
		a.can.dim.v[dim] = 1
		a.state = atomResolved
		add(a)
	}

	var nextArbID int32
	for _, ru := range rawU {
		a := &atom{
			code:        ru.Code,
			ci:          ru.CodeCI,
			metric:      ru.Metric == "yes",
			base:        -1,
			arbID:       -1,
			def:         ru.Value.Unit,
			names:       ru.Meta.Names,
			printSymbol: ru.Meta.PrintSymbol,
			property:    ru.Meta.Property,
			class:       ru.Class,
		}
		if ru.Special == "yes" {
			fn := ru.Value.Function
			if fn == nil {
				panic("mu: special unit " + strconv.Quote(ru.Code) + ": missing <function>")
			}
			a.fnName = fn.Name
			fv, ok := new(big.Rat).SetString(fn.Value)
			if !ok {
				panic("mu: special unit " + strconv.Quote(ru.Code) + ": bad function value " + strconv.Quote(fn.Value))
			}
			a.fnValue = fv
			a.fnValueStr = fn.Value
			a.fnUnit = fn.Unit
		} else {
			if ru.Value.Value == "" {
				panic("mu: unit " + strconv.Quote(ru.Code) + ": missing value")
			}
			v, ok := new(big.Rat).SetString(ru.Value.Value)
			if !ok {
				panic("mu: unit " + strconv.Quote(ru.Code) + ": bad value " + strconv.Quote(ru.Value.Value))
			}
			a.value = v
			a.valueStr = ru.Value.Value
		}
		if ru.Arbitrary == "yes" {
			a.arbID = nextArbID
			nextArbID++
			t.arbCodes = append(t.arbCodes, a.code)
		}
		add(a)
	}

	for _, a := range t.list {
		t.resolve(a)
	}
	return t
}

// resolve computes a's canonical form. Definitions reference other atoms, so this is a memoized DFS with cycle
// colouring; it is a no-op once a is resolved.
func (t *dataSet) resolve(a *atom) {
	switch a.state {
	case atomResolved:
		return
	case atomResolving:
		panic("mu: cyclic definition involving " + strconv.Quote(a.code))
	}
	a.state = atomResolving

	switch {
	case a.fnName != "":
		t.resolveSpecial(a)
	case a.arbID >= 0:
		t.resolveArbitrary(a)
	default:
		c := mustParse(a.code, a.def, t)
		c.mag = c.mag.mul(rat{a.value})
		if len(c.arb) != 0 {
			panic("mu: ratio unit " + strconv.Quote(a.code) + " defined via arbitrary unit")
		}
		a.can = c
	}
	a.state = atomResolved
}

// resolveSpecial resolves a special (non-ratio) atom: gamma is the exact magnitude and dimension of <function>/@value x
// <function>/@Unit.
func (t *dataSet) resolveSpecial(a *atom) {
	fn := specialFuncs[a.fnName]
	if fn == nil {
		panic("mu: special unit " + strconv.Quote(a.code) + ": unknown function " + strconv.Quote(a.fnName))
	}
	c := mustParse(a.code, a.fnUnit, t)
	if len(c.arb) != 0 || c.sp != nil {
		panic("mu: special unit " + strconv.Quote(a.code) + ": bad defining unit " + strconv.Quote(a.fnUnit))
	}
	c.mag = c.mag.mul(rat{a.fnValue})
	a.sp = fn
	c.sp = fn
	a.can = c
}

func (t *dataSet) resolveArbitrary(a *atom) {
	c := mustParse(a.code, a.def, t)
	c.mag = c.mag.mul(rat{a.value})
	if len(c.arb) == 0 {
		if c.dim != (Dimension{}) {
			panic("mu: arbitrary unit " + strconv.Quote(a.code) + " has dimensions")
		}
		c.arb = []arbTerm{{id: a.arbID, exp: 1}}
	}
	a.can = c
}

func mustParse(who string, expr string, t *dataSet) canonical {
	c, _, err := parse(expr, t, false)
	if err != nil {
		panic("mu: unit " + strconv.Quote(who) + ": bad definition " + strconv.Quote(expr) + ": " + err.Error())
	}
	return c
}

// lookupAtom resolves an atom during the build: public lookups happen after init, when every atom is already resolved.
func (t *dataSet) lookupAtom(a *atom) canonical {
	t.resolve(a)
	return a.can
}

// freshTables backs BenchmarkTableInit, which must measure the build rather than the OnceValue memoization.
func freshTables() *dataSet { return buildTables() }

func Generate(out io.Writer) error {
	t := getTables()
	var b bytes.Buffer
	b.WriteString("// Code generated by cmd/ucumgen; DO NOT EDIT.\n\npackage mu\n\n")
	fmt.Fprintf(&b, "const genVersion, genRevision = %q, %q\n\n", t.release.Version, t.release.Revision)

	b.WriteString(`// genPrefix is a metric prefix as static data. val is the exact
// magnitude in big.Rat string form, materialized by loadTables.
type genPrefix struct {
	code, ci    string
	val         string
	names       []string
	printSymbol string
}

`)
	fmt.Fprintf(&b, "// genPrefixes is in lookup order: longest code first.\nvar genPrefixes = [%d]genPrefix{\n", len(t.prefixes))
	for i := range t.prefixes {
		p := &t.prefixes[i]
		fmt.Fprintf(&b, "{code: %q, ci: %q, val: %q", p.code, p.ci, p.value.RatString())
		writeStrings(&b, "names", p.names)
		if p.printSymbol != "" {
			fmt.Fprintf(&b, ", printSymbol: %q", p.printSymbol)
		}
		b.WriteString("},\n")
	}
	b.WriteString("}\n\n")

	fmt.Fprintf(&b, "// genPrefixesCI indexes genPrefixes in case-insensitive lookup order: longest ci first.\nvar genPrefixesCI = [%d]uint8{", len(t.prefixesCI))
	for i, idx := range t.prefixesCI {
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(&b, "%d", idx)
	}
	b.WriteString("}\n\n")

	b.WriteString(`// genAtom is a unit atom as static data, fully resolved: mag is the
// canonical magnitude in big.Rat string form, canDim the canonical dimension, arb the canonical arbitrary-unit factors.
// The special-function pointer is not data: loadTables re-links it from fnName via specialFuncs.
type genAtom struct {
	code, ci    string
	metric      bool
	base        int8
	arbID       int32
	names       []string
	printSymbol string
	property    string
	class       string
	dim         string
	def         string
	valueStr    string
	fnName      string
	fnValueStr  string
	fnUnit      string
	mag         string
	canDim      [7]int8
	arb         []arbTerm
}

`)
	fmt.Fprintf(&b, "// genAtoms is in document order, bases first.\nvar genAtoms = [%d]genAtom{\n", len(t.list))
	for _, a := range t.list {
		writeGenAtom(&b, a)
	}
	b.WriteString("}\n\n")

	fmt.Fprintf(&b, "// genArbCodes is the atom code of each arbitrary-unit id.\nvar genArbCodes = [%d]string{", len(t.arbCodes))
	for i, c := range t.arbCodes {
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(&b, "%q", c)
	}
	b.WriteString("}\n")

	src, err := format.Source(b.Bytes())
	if err != nil {
		return fmt.Errorf("mu: formatting generated tables: %w", err)
	}
	_, err = out.Write(src)
	return err
}

// writeGenAtom emits one atom literal. Zero-valued fields are omitted.
func writeGenAtom(b *bytes.Buffer, a *atom) {
	fmt.Fprintf(b, "{code: %q, ci: %q", a.code, a.ci)
	if a.metric {
		b.WriteString(", metric: true")
	}
	fmt.Fprintf(b, ", base: %d, arbID: %d", a.base, a.arbID)
	writeStrings(b, "names", a.names)
	if a.printSymbol != "" {
		fmt.Fprintf(b, ", printSymbol: %q", a.printSymbol)
	}
	if a.property != "" {
		fmt.Fprintf(b, ", property: %q", a.property)
	}
	if a.class != "" {
		fmt.Fprintf(b, ", class: %q", a.class)
	}
	if a.dim != "" {
		fmt.Fprintf(b, ", dim: %q", a.dim)
	}
	if a.def != "" {
		fmt.Fprintf(b, ", def: %q", a.def)
	}
	if a.valueStr != "" {
		fmt.Fprintf(b, ", valueStr: %q", a.valueStr)
	}
	if a.fnName != "" {
		fmt.Fprintf(b, ", fnName: %q", a.fnName)
	}
	if a.fnValueStr != "" {
		fmt.Fprintf(b, ", fnValueStr: %q", a.fnValueStr)
	}
	if a.fnUnit != "" {
		fmt.Fprintf(b, ", fnUnit: %q", a.fnUnit)
	}
	fmt.Fprintf(b, ", mag: %q", a.can.mag.rat.RatString())
	if a.can.dim != (Dimension{}) {
		fmt.Fprintf(b, ", canDim: [7]int8{%s}", dimList(a.can.dim))
	}
	if len(a.can.arb) != 0 {
		b.WriteString(", arb: []arbTerm{")
		for i, at := range a.can.arb {
			if i > 0 {
				b.WriteString(", ")
			}
			fmt.Fprintf(b, "{id: %d, exp: %d}", at.id, at.exp)
		}
		b.WriteString("}")
	}
	b.WriteString("},\n")
}

func writeStrings(b *bytes.Buffer, field string, ss []string) {
	if len(ss) == 0 {
		return
	}
	fmt.Fprintf(b, ", %s: []string{", field)
	for i, s := range ss {
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(b, "%q", s)
	}
	b.WriteString("}")
}

// dimList renders a dimension vector with trailing zeros trimmed.
func dimList(d Dimension) string {
	n := len(d.v)
	for n > 0 && d.v[n-1] == 0 {
		n--
	}
	parts := make([]string, n)
	for i := range parts {
		parts[i] = strconv.Itoa(int(d.v[i]))
	}
	return strings.Join(parts, ", ")
}
