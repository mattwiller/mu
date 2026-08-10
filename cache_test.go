package mu

import (
	"errors"
	"strconv"
	"testing"

	"github.com/mattwiller/mu/internal/hash"
	"gotest.tools/v3/assert"
)

func TestCacheHit(t *testing.T) {
	c1, err := NewConverter("kg", "[lb_av]")
	assert.NilError(t, err)
	c2, err := NewConverter("kg", "[lb_av]")
	assert.NilError(t, err)
	assert.Check(t, c1 == c2, "second NewConverter did not return the cached converter")
	u1, err := Parse("kg.m/s2")
	assert.NilError(t, err)
	u2, err := Parse("kg.m/s2")
	assert.NilError(t, err)
	assert.Check(t, u1 == u2, "second Parse did not return the cached unit")
}

// collidingLengthPairs returns two valid length-unit conversion pairs that hash to the same conv-cache set (guaranteed
// by the pigeonhole principle over all length-unit pairs).
func collidingLengthPairs(t *testing.T) (p1, p2 [2]string) {
	t.Helper()
	tb := getTables()
	dimL := Dimension{v: [7]int8{1, 0, 0, 0, 0, 0, 0}}
	var length []string
	for _, a := range tb.list {
		u := mustParseT(t, a.code)
		if len(u.can.arb) == 0 && u.can.sp == nil && u.can.dim == dimL {
			length = append(length, a.code)
		}
	}
	seen := make(map[uint64][2]string)
	for _, a := range length {
		for _, b := range length {
			if a == b {
				continue
			}
			set := hash.Pair(a, b) & 4095 // 4096 sets in internal/cache
			if prev, ok := seen[set]; ok && prev != [2]string{a, b} {
				return prev, [2]string{a, b}
			}
			seen[set] = [2]string{a, b}
		}
	}
	t.Fatalf("no set collision among %d length-unit pairs", len(length)*len(length))
	return p1, p2
}

// TestCacheCollision finds two valid pairs that hash to the same set and asserts the cache never returns a converter
// for the wrong pair.
func TestCacheCollision(t *testing.T) {
	p1, p2 := collidingLengthPairs(t)
	t.Logf("colliding pairs: %v and %v", p1, p2)
	// Expected values, built cache-free.
	c1, err := newConverter(mustParseT(t, p1[0]), mustParseT(t, p1[1]))
	assert.NilError(t, err)
	c2, err := newConverter(mustParseT(t, p2[0]), mustParseT(t, p2[1]))
	assert.NilError(t, err)
	v1, err := c1.Float64(1)
	assert.NilError(t, err)
	v2, err := c2.Float64(1)
	assert.NilError(t, err)
	assert.Assert(t, relDiff(v1, v2) >= 1e-9, "pairs %v and %v are too similar to distinguish", p1, p2)

	for i := 0; i < 6; i++ {
		got, err := Convert(1, p1[0], p1[1])
		assert.NilError(t, err, "pair %v under collision", p1)
		assert.Assert(t, relDiff(got, v1) <= 1e-12, "pair %v under collision: got %v; want %v", p1, got, v1)
		got, err = Convert(1, p2[0], p2[1])
		assert.NilError(t, err, "pair %v under collision", p2)
		assert.Assert(t, relDiff(got, v2) <= 1e-12, "pair %v under collision: got %v; want %v", p2, got, v2)
	}
}

// TestCacheTwoWay asserts the cache is two-way set-associative: two hot pairs colliding on one set both stay resident,
// so interleaved calls return the identical converter instead of rebuilding on every call. The eviction policy itself
// is pinned down in internal/cache; this is the end-to-end check that the real converter cache does not thrash.
func TestCacheTwoWay(t *testing.T) {
	p1, p2 := collidingLengthPairs(t)
	t.Logf("colliding pairs: %v and %v", p1, p2)
	var prev1, prev2 *Converter
	for i := 0; i < 4; i++ {
		c1, err := NewConverter(p1[0], p1[1])
		assert.NilError(t, err)
		c2, err := NewConverter(p2[0], p2[1])
		assert.NilError(t, err)
		if i > 0 {
			assert.Check(t, c1 == prev1, "pair %v thrashed by colliding pair %v: converter rebuilt", p1, p2)
			assert.Check(t, c2 == prev2, "pair %v thrashed by colliding pair %v: converter rebuilt", p2, p1)
		}
		prev1, prev2 = c1, c2
	}
}

// TestCacheNegative asserts errors are cached: the second lookup returns the identical error value, not a freshly built
// one.
func TestCacheNegative(t *testing.T) {
	_, err1 := NewConverter("zz-negative-1", "m")
	_, err2 := NewConverter("zz-negative-1", "m")
	assert.Assert(t, err1 != nil && err2 != nil, "want errors")
	assert.Check(t, err1 == err2, "negative result not cached: errors differ")
	assert.Check(t, errors.Is(err1, ErrUnknownUnit), "error does not wrap ErrUnknownUnit: %v", err1)
	_, perr1 := Parse("zz-negative-2")
	_, perr2 := Parse("zz-negative-2")
	assert.Check(t, perr1 != nil && perr1 == perr2, "unit cache did not cache the negative result")
}

// TestCacheJunkSweep asserts that sweeping many junk keys through the cache does not permanently displace a hot pair:
// it is reinserted on its very next use.
func TestCacheJunkSweep(t *testing.T) {
	_, err := NewConverter("kg", "[lb_av]")
	assert.NilError(t, err)
	// Sweep far more junk pairs than there are slots.
	for i := 0; i < 5000; i++ {
		_, _ = NewConverter("zz-junk-"+strconv.Itoa(i), "zz-junk-"+strconv.Itoa(i)+"-x")
	}
	// The hot pair must still convert correctly...
	got, err := Convert(1, "kg", "[lb_av]")
	assert.NilError(t, err, "hot pair after junk sweep")
	assert.Assert(t, relDiff(got, 2.2046226218487757) <= 1e-12, "hot pair after junk sweep: got %v", got)
	// ...and after one rebuilding call, the very next lookup is a hit again.
	back1, err := NewConverter("kg", "[lb_av]")
	assert.NilError(t, err)
	back2, err := NewConverter("kg", "[lb_av]")
	assert.NilError(t, err)
	assert.Check(t, back1 == back2, "hot pair was not reinserted on next use")
}
