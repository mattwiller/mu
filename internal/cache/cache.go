// Package cache holds the lookup cache behind mu, mu/dec and mu/apd. It lives in internal so all three share one
// implementation without exporting it.
package cache

import (
	"sync/atomic"

	"github.com/mattwiller/mu/internal/hash"
)

// Lock-free, fixed-size, two-way set-associative cache. A missed or evicted entry is rebuilt, and the slot overwritten.
// Two ways per set keep a pair of hot keys that collide on one index resident instead of thrashing.
//
// The cache is dumb storage: load and store only. The miss paths — parsing a unit, building a converter — live on each
// package's modeState, which is the only place that knows which case-sensitivity variant to parse against.
//
// Keys are a pair of strings, because three of the four caches are keyed on a (from, to) conversion pair. The unit
// cache passes "" as the second key, which costs it the extra argument and a length-only string compare per hit — about
// 0.8ns, or 20% of a cached Parse. hash.Pair short-circuits the empty half, so the hashing itself is unchanged. The
// converter paths, where the second key was always there, are unaffected.

// sets is the number of sets in every cache: 4096 sets of two ways, ~64KB of pointers, never grows. It is a package
// constant rather than a per-cache parameter because Go has no const generics, and a slice would put a bounds check on
// the hit path.
const sets = 4096

// Entry is one cached result. Entries are immutable once stored, so a reader that wins the race against an evicting
// writer still sees a consistent value.
type Entry[V any] struct {
	K1, K2 string
	V      V
	Err    error // negative results are cached too: dirty input repeats
}

// Cache maps a (K1, K2) string pair to a V. The zero value is ready to use. V is a pointer in every instantiation, so
// all of them share one GC-shape stencil and the hit path stays free of dictionary lookups.
type Cache[V any] struct {
	slots [sets][2]atomic.Pointer[Entry[V]]
}

// index is the set a key maps to.
func index(k1, k2 string) uint64 { return hash.Pair(k1, k2) & (sets - 1) }

// Load returns the cached entry for the (k1, k2) key, if either way of the set holds it.
func (c *Cache[V]) Load(k1, k2 string) (*Entry[V], bool) {
	i := index(k1, k2)
	if e := c.slots[i][0].Load(); e != nil && e.K1 == k1 && e.K2 == k2 {
		return e, true
	}
	if e := c.slots[i][1].Load(); e != nil && e.K1 == k1 && e.K2 == k2 {
		return e, true
	}
	return nil, false
}

// Store writes the entry for the (k1, k2) key into way 0, demoting whatever way 0 held into way 1. Way 0 is therefore
// the most recent key to touch the set and way 1 the one before it, so two hot keys colliding on one set both stay
// resident while a stream of cold keys ages out through way 1.
//
// Inserting into way 0 unconditionally is what keeps the cache self-healing. Skipping the write when way 0 is occupied
// would instead let the first key into a set hold way 0 for the life of the process: the caches are process-global, and
// negative results are cached, so one burst of dirty or adversarial input would strand every set on a single usable
// way.
//
// The demote and the insert are two separate stores, so a concurrent reader can briefly see the demoted entry in both
// ways, or in neither. Both are harmless: entries are immutable and a miss only costs a rebuild.
func (c *Cache[V]) Store(k1, k2 string, v V, err error) {
	i := index(k1, k2)
	e := &Entry[V]{K1: k1, K2: k2, V: v, Err: err}
	if old := c.slots[i][0].Load(); old != nil && (old.K1 != k1 || old.K2 != k2) {
		c.slots[i][1].Store(old)
	}
	c.slots[i][0].Store(e)
}
