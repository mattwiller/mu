package mu

import (
	"testing"

	"gotest.tools/v3/assert"
	"gotest.tools/v3/assert/cmp"
)

// TestTableInit asserts the embedded data builds without panicking and that every atom resolves.
func TestTableInit(t *testing.T) {
	tb := getTables() // panics on malformed embedded data
	assert.Check(t, cmp.Equal(len(tb.list), 312), "want 312 atoms (7 base + 305 units)")
	assert.Check(t, cmp.Equal(len(tb.prefixes), 24))
	bases := 0
	for _, a := range tb.list {
		if a.base >= 0 {
			bases++
		}
		assert.Check(t, a.can.mag.rat != nil, "atom %q not resolved", a.code)
	}
	assert.Check(t, cmp.Equal(bases, 7), "want 7 base units")
	// Prefixes are sorted longest-first so "da" beats "d".
	assert.Check(t, cmp.Equal(len(tb.prefixes[0].code), 2), "prefixes not sorted longest-first: first is %q", tb.prefixes[0].code)
	// prefixesCI must sort longest-first over the CODE attributes too, whose
	// lengths differ from the case-sensitive codes' (Ti is TIB, M is MA).
	assert.Check(t, cmp.Equal(len(tb.prefixesCI), len(tb.prefixes)), "prefixesCI does not index every prefix")
	for i := 1; i < len(tb.prefixesCI); i++ {
		prev, cur := tb.prefixes[tb.prefixesCI[i-1]].ci, tb.prefixes[tb.prefixesCI[i]].ci
		assert.Check(t, len(prev) >= len(cur),
			"prefixesCI not sorted longest-first: %q before %q", prev, cur)
	}
}

// TestEveryAtomRoundTrip parses every atom, converts 1.0 to its base form and back, and asserts the round trip is
// lossless.
func TestEveryAtomRoundTrip(t *testing.T) {
	tb := getTables()
	for _, a := range tb.list {
		code := a.code
		u, err := caseSensitiveState.parse(code)
		if !assert.Check(t, cmp.Nil(err), "Parse(%q): %v", code, err) {
			continue
		}
		// The canonical form names an arbitrary atom by its own code, so this
		// works for arbitrary units too.
		target := u.Canonical().String()
		fwd, err := newConverter(u, mustParseT(t, target))
		if !assert.Check(t, cmp.Nil(err), "%q -> %q: %v", code, target, err) {
			continue
		}
		back, err := newConverter(mustParseT(t, target), u)
		if !assert.Check(t, cmp.Nil(err), "%q -> %q: %v", target, code, err) {
			continue
		}
		f, err := fwd.Float64(1)
		assert.NilError(t, err, "%q -> %q", code, target)
		got, err := back.Float64(f)
		assert.NilError(t, err, "%q -> %q", target, code)
		d := relDiff(got, 1)
		assert.Check(t, d <= 1e-12, "atom %q round trip: got %v, want 1 (rel diff %g)", code, got, d)
	}
}
