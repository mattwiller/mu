package hash_test

import (
	"hash/fnv"
	"hash/maphash"
	"math"
	"testing"

	"github.com/mattwiller/mu"
	"github.com/mattwiller/mu/internal/hash"
)

// Set count from internal/cache, duplicated here so the distribution assertions run at the table size the caches
// actually use.
const cacheSets = 4096

// hashBenchStrings spans the 1–12 byte range typical of UCUM unit codes.
var hashBenchStrings = []string{
	"m", "kg", "Cel", "m/s", "[in_i]", "mm[Hg]", "kg.m/s2", "10*-7.N/A2",
}

// hashCorpus builds the working set the caches actually see: every atom code, every prefixed form of the metric atoms,
// and the exponent suffixes that appear on area and volume units. Codes longer than 12 bytes are dropped, as the hashes
// are tuned for the short-code case.
func hashCorpus(tb testing.TB) []string {
	tb.Helper()
	seen := make(map[string]bool)
	var out []string
	add := func(s string) {
		if len(s) <= 12 && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	prefixes := mu.Prefixes()
	for _, a := range mu.Units() {
		for _, exp := range [...]string{"", "2", "3"} {
			add(a.Code + exp)
			if !a.IsMetric {
				continue
			}
			for _, p := range prefixes {
				add(p.Code + a.Code + exp)
			}
		}
	}
	return out
}

// hashStats buckets n keys into slots and reports how evenly they landed, where hashOf maps a key index to its raw
// hash. chi2 is the chi-square statistic against a uniform distribution; for a hash indistinguishable from random it
// sits near slots, with a standard deviation of sqrt(2*slots). occupied is the number of sets any key reached at all,
// which bounds how many distinct keys can be resident at once at two ways per set.
func hashStats(n, slots int, hashOf func(i int) uint64) (occupied, maxDepth int, chi2 float64) {
	buckets := make([]int, slots)
	for i := 0; i < n; i++ {
		buckets[hashOf(i)&uint64(slots-1)]++
	}
	want := float64(n) / float64(slots)
	for _, got := range buckets {
		if got > 0 {
			occupied++
		}
		if got > maxDepth {
			maxDepth = got
		}
		chi2 += (float64(got) - want) * (float64(got) - want) / want
	}
	return occupied, maxDepth, chi2
}

// TestHashDistribution holds Pair to a uniformity bar on the real unit-code working set, on both the single-key and
// pair-key workloads, at the set count in internal/cache.
//
// This is what guards fmix64. hashString ends on a multiply by fnvPrime, whose carries travel towards the high bits
// only, so on its own it leaves the low bits that the caches mask dependent on little more than the first two bytes of
// each absorbed word. Dropping the finalizer fails these thresholds by more than an order of magnitude: chi2 runs 63112
// on the unit keys and 138051 on the pair keys against 4096 expected, with the unit keys reaching 37% of the sets and
// the pair keys peaking at depth 221.
//
// The seed is randomised per process, so each run samples a different seed. The thresholds sit well above what a
// 200-seed sweep produced (unit keys peaked at chi2 4339 and depth 11, pair keys at chi2 4328 and depth 31), which is
// enough margin that the test is not flaky while still catching a regression that costs the hash its uniformity.
func TestHashDistribution(t *testing.T) {
	keys := hashCorpus(t)
	if len(keys) < 1000 {
		t.Fatalf("corpus too small to be meaningful: %d keys", len(keys))
	}

	// Pair workload: every code converted to a handful of common targets.
	targets := [...]string{"m", "kg", "s", "m2", "cm3", "[in_i]"}
	type pair struct{ from, to string }
	pairs := make([]pair, 0, len(keys)*len(targets))
	for _, k := range keys {
		for _, to := range targets {
			pairs = append(pairs, pair{k, to})
		}
	}

	cases := []struct {
		name     string
		slots    int
		n        int
		hashOf   func(i int) uint64
		maxDepth int
		maxChi2  float64
	}{{
		name: "Pair/unitKeys", slots: cacheSets, n: len(keys),
		hashOf:   func(i int) uint64 { return hash.Pair(keys[i], "") },
		maxDepth: 30, maxChi2: 4096 + 10*91, // 10 sd above the expected 4096
	}, {
		name: "Pair/convKeys", slots: cacheSets, n: len(pairs),
		hashOf:   func(i int) uint64 { return hash.Pair(pairs[i].from, pairs[i].to) },
		maxDepth: 60, maxChi2: 4096 + 10*91, // 10 sd above the expected 4096
	}}

	for _, c := range cases {
		occupied, maxDepth, chi2 := hashStats(c.n, c.slots, c.hashOf)
		t.Logf("%-22s %6d keys -> %4d/%d slots used (%5.1f%%), max depth %3d, chi2 %9.0f",
			c.name, c.n, occupied, c.slots,
			100*float64(occupied)/float64(c.slots), maxDepth, chi2)
		if chi2 > c.maxChi2 {
			t.Errorf("%s: chi2 %.0f exceeds %.0f; keys are not spreading uniformly",
				c.name, chi2, c.maxChi2)
		}
		if maxDepth > c.maxDepth {
			t.Errorf("%s: max slot depth %d exceeds %d", c.name, maxDepth, c.maxDepth)
		}
		// Occupancy for a uniform hash is the Poisson expectation, not 100%:
		// with n keys in s slots a slot is empty with probability e^(-n/s).
		want := float64(c.slots) * (1 - math.Exp(-float64(c.n)/float64(c.slots)))
		if float64(occupied) < want*0.97 {
			t.Errorf("%s: %d of %d slots reachable, want >=%.0f (97%% of the Poisson expectation %.0f)",
				c.name, occupied, c.slots, want*0.97, want)
		}
	}
}

// TestHashAvalanche asserts every byte of a key reaches the low bits that the caches mask for the slot index.
//
// It is the sharper half of the fmix64 guard: because hashString absorbs a whole 8-byte word at a time and its carries
// only travel towards the high bits, without the finalizer only bytes 0 and 1 of each word move the index at all. Keys
// agreeing on those bytes and on length then collide for every seed, so a pair like "cm2"/"cm3" can never be cached at
// the same time.
func TestHashAvalanche(t *testing.T) {
	const mask = cacheSets - 1
	for _, base := range []string{"kg.m/s2", "cm3", "mm[Hg]", "10*-7.N/A2"} {
		for pos := 0; pos < len(base); pos++ {
			moved := 0
			for v := 0; v < 256; v++ {
				if base[pos] == byte(v) {
					continue
				}
				b := []byte(base)
				b[pos] = byte(v)
				if hash.Pair(string(b), "")&mask != hash.Pair(base, "")&mask {
					moved++
				}
			}
			// A byte that reaches the index moves it for nearly every
			// substitution; about 1 in 4096 lands on the same set by chance.
			if moved < 200 {
				t.Errorf("Pair(%q, \"\"): byte %d moved the set only %d/255 times, want >=200"+
					" (that byte barely reaches the slot index)", base, pos, moved)
			}
		}
	}
}

// BenchmarkHashString compares the handwritten word-at-a-time FNV mix against maphash and the stdlib FNV implementation
// on short strings. The handwritten arm is the single-string key path the unit cache takes, Pair with an empty second
// key.
func BenchmarkHashString(b *testing.B) {
	var sink uint64

	b.Run("handwritten", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			sink = hash.Pair(hashBenchStrings[i%len(hashBenchStrings)], "")
		}
	})

	b.Run("maphash", func(b *testing.B) {
		seed := maphash.MakeSeed()
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			sink = maphash.String(seed, hashBenchStrings[i%len(hashBenchStrings)])
		}
	})

	b.Run("stdlib-fnv", func(b *testing.B) {
		h := fnv.New64a()
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			h.Reset()
			if _, err := h.Write([]byte(hashBenchStrings[i%len(hashBenchStrings)])); err != nil {
				b.Fatal(err)
			}
			sink = h.Sum64()
		}
	})

	_ = sink
}

// BenchmarkHashPair exercises the two-string combine used by the conversion cache key, against equivalent maphash and
// stdlib FNV pairings.
func BenchmarkHashPair(b *testing.B) {
	var sink uint64

	b.Run("handwritten", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			s := hashBenchStrings[i%len(hashBenchStrings)]
			sink = hash.Pair(s, "[lb_av]")
		}
	})

	b.Run("maphash", func(b *testing.B) {
		seed := maphash.MakeSeed()
		var h maphash.Hash
		h.SetSeed(seed)
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			h.Reset()
			if _, err := h.WriteString(hashBenchStrings[i%len(hashBenchStrings)]); err != nil {
				b.Fatal(err)
			}
			h.WriteByte(0) // separator, so "ab"+"c" != "a"+"bc"
			if _, err := h.WriteString("[lb_av]"); err != nil {
				b.Fatal(err)
			}
			sink = h.Sum64()
		}
	})

	b.Run("stdlib-fnv", func(b *testing.B) {
		h := fnv.New64a()
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			h.Reset()
			if _, err := h.Write([]byte(hashBenchStrings[i%len(hashBenchStrings)])); err != nil {
				b.Fatal(err)
			}
			h.Write([]byte{0})
			if _, err := h.Write([]byte("[lb_av]")); err != nil {
				b.Fatal(err)
			}
			sink = h.Sum64()
		}
	})

	_ = sink
}
