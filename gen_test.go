//go:build ucumgen

package mu

import (
	"slices"
	"testing"

	"gotest.tools/v3/assert"
	"gotest.tools/v3/assert/cmp"
)

// TestGeneratedTablesMatchXML rebuilds the tables from the embedded ucum-essence.xml and asserts they are equivalent to
// the generated tables in tables_gen.go, so dropping in a new XML without regenerating fails here. The comparison is
// field by field rather than reflect.DeepEqual, which would trip on the deliberately unpopulated value/fnValue/sp
// fields.
func TestGeneratedTablesMatchXML(t *testing.T) {
	built := buildTables()

	assert.Check(t, cmp.Equal(genVersion, built.release.Version))
	assert.Check(t, cmp.Equal(genRevision, built.release.Revision))

	assert.Assert(t, cmp.Equal(len(genPrefixes), len(built.prefixes)))
	for i := range genPrefixes {
		gp, bp := &genPrefixes[i], &built.prefixes[i]
		assert.Check(t, cmp.Equal(gp.code, bp.code), "prefix %d", i)
		assert.Check(t, cmp.Equal(gp.ci, bp.ci), "prefix %q", gp.code)
		assert.Check(t, cmp.Equal(gp.val, bp.value.RatString()), "prefix %q", gp.code)
		assert.Check(t, slices.Equal(gp.names, bp.names), "prefix %q names", gp.code)
		assert.Check(t, cmp.Equal(gp.printSymbol, bp.printSymbol), "prefix %q", gp.code)
	}

	assert.Assert(t, cmp.Equal(len(genPrefixesCI), len(built.prefixesCI)))
	for i, idx := range genPrefixesCI {
		assert.Check(t, cmp.Equal(int(idx), built.prefixesCI[i]), "prefixesCI %d", i)
	}

	assert.Assert(t, cmp.Equal(len(genAtoms), len(built.list)))
	for i := range genAtoms {
		ga, ba := &genAtoms[i], built.list[i]
		assert.Check(t, cmp.Equal(ga.code, ba.code), "atom %d", i)
		assert.Check(t, cmp.Equal(ga.ci, ba.ci), "atom %q", ga.code)
		assert.Check(t, cmp.Equal(ga.metric, ba.metric), "atom %q", ga.code)
		assert.Check(t, cmp.Equal(ga.base, ba.base), "atom %q", ga.code)
		assert.Check(t, cmp.Equal(ga.arbID, ba.arbID), "atom %q", ga.code)
		assert.Check(t, slices.Equal(ga.names, ba.names), "atom %q names", ga.code)
		assert.Check(t, cmp.Equal(ga.printSymbol, ba.printSymbol), "atom %q", ga.code)
		assert.Check(t, cmp.Equal(ga.property, ba.property), "atom %q", ga.code)
		assert.Check(t, cmp.Equal(ga.class, ba.class), "atom %q", ga.code)
		assert.Check(t, cmp.Equal(ga.dim, ba.dim), "atom %q", ga.code)
		assert.Check(t, cmp.Equal(ga.def, ba.def), "atom %q", ga.code)
		assert.Check(t, cmp.Equal(ga.valueStr, ba.valueStr), "atom %q", ga.code)
		assert.Check(t, cmp.Equal(ga.fnName, ba.fnName), "atom %q", ga.code)
		assert.Check(t, cmp.Equal(ga.fnValueStr, ba.fnValueStr), "atom %q", ga.code)
		assert.Check(t, cmp.Equal(ga.fnUnit, ba.fnUnit), "atom %q", ga.code)
		assert.Check(t, cmp.Equal(ga.mag, ba.can.mag.rat.RatString()), "atom %q magnitude", ga.code)
		assert.Check(t, cmp.Equal(ga.canDim, ba.can.dim.v), "atom %q dimension", ga.code)
		assert.Check(t, slices.Equal(ga.arb, ba.can.arb), "atom %q arbitrary terms", ga.code)
	}

	assert.Assert(t, cmp.Equal(len(genArbCodes), len(built.arbCodes)))
	for i, c := range genArbCodes {
		assert.Check(t, cmp.Equal(c, built.arbCodes[i]), "arb code %d", i)
	}
}
