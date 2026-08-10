package cache

import (
	"errors"
	"strconv"
	"testing"
)

// val is a stand-in for the pointer values the real caches hold.
type val struct{ n int }

// collidingKeys returns n distinct (k1, k2) keys that all hash to the same set, found by brute force against the live
// per-process seed.
func collidingKeys(t *testing.T, n int) [][2]string {
	t.Helper()
	bySet := make(map[uint64][][2]string)
	for i := 0; i < 1<<20; i++ {
		k := [2]string{"k" + strconv.Itoa(i), "v" + strconv.Itoa(i)}
		s := index(k[0], k[1])
		bySet[s] = append(bySet[s], k)
		if len(bySet[s]) == n {
			return bySet[s]
		}
	}
	t.Fatalf("no %d-way set collision found", n)
	return nil
}

// TestLoadStore covers the basics: a stored key comes back, an absent one misses, and a re-store of the same key
// replaces the value in place.
func TestLoadStore(t *testing.T) {
	var c Cache[*val]
	want := &val{1}
	c.Store("a", "b", want, nil)

	e, ok := c.Load("a", "b")
	if !ok || e.V != want {
		t.Fatalf("Load(a, b) = %v, %v; want %v, true", e, ok, want)
	}
	if _, ok := c.Load("a", "c"); ok {
		t.Error("Load(a, c) hit on a key that was never stored")
	}
	if _, ok := c.Load("b", "a"); ok {
		t.Error("Load(b, a) hit: the two key halves are not distinguished")
	}

	next := &val{2}
	c.Store("a", "b", next, nil)
	if e, ok := c.Load("a", "b"); !ok || e.V != next {
		t.Fatalf("after re-store, Load(a, b) = %v, %v; want %v, true", e, ok, next)
	}
}

// TestStoreError asserts negative results round-trip: dirty input repeats, so the error must be cached rather than
// rebuilt.
func TestStoreError(t *testing.T) {
	var c Cache[*val]
	want := errors.New("boom")
	c.Store("a", "b", nil, want)

	e, ok := c.Load("a", "b")
	if !ok {
		t.Fatal("Load missed a stored negative result")
	}
	if e.Err != want || e.V != nil {
		t.Fatalf("Load = %v, %v; want nil, %v", e.V, e.Err, want)
	}
}

// TestTwoWay asserts the two ways do their job: two hot keys colliding on one set both stay resident, so neither evicts
// the other no matter how long they alternate.
func TestTwoWay(t *testing.T) {
	keys := collidingKeys(t, 2)
	var c Cache[*val]
	v0, v1 := &val{0}, &val{1}
	c.Store(keys[0][0], keys[0][1], v0, nil)
	c.Store(keys[1][0], keys[1][1], v1, nil)

	for i := 0; i < 4; i++ {
		e0, ok0 := c.Load(keys[0][0], keys[0][1])
		e1, ok1 := c.Load(keys[1][0], keys[1][1])
		if !ok0 || e0.V != v0 {
			t.Fatalf("round %d: key %v evicted by its set-mate %v", i, keys[0], keys[1])
		}
		if !ok1 || e1.V != v1 {
			t.Fatalf("round %d: key %v evicted by its set-mate %v", i, keys[1], keys[0])
		}
	}
}

// TestStoreDemotes pins down the eviction policy: a store lands in way 0 and pushes the previous way-0 entry into way
// 1, so the two most recent keys of a set are the resident ones.
func TestStoreDemotes(t *testing.T) {
	keys := collidingKeys(t, 3)
	var c Cache[*val]
	for i, k := range keys {
		c.Store(k[0], k[1], &val{i}, nil)
	}
	// The last two stores are resident; the first has aged out through way 1.
	if _, ok := c.Load(keys[0][0], keys[0][1]); ok {
		t.Errorf("key %v still resident after two later keys hit its set", keys[0])
	}
	for _, i := range []int{1, 2} {
		if e, ok := c.Load(keys[i][0], keys[i][1]); !ok || e.V.n != i {
			t.Errorf("key %v (one of the two most recent in its set) not resident", keys[i])
		}
	}
}

// TestNoFossilWay asserts the cache is self-healing: no key can hold way 0 against the traffic that follows it.
// Sweeping cold keys through a set must not lock a hot key out of it, which is what a store policy that skipped an
// occupied way 0 would do — the caches are process-global and cache negative results, so one burst of dirty input would
// strand every set on one way.
func TestNoFossilWay(t *testing.T) {
	var c Cache[*val]
	// Fill every set several times over with cold keys.
	for i := 0; i < 4*sets; i++ {
		c.Store("cold"+strconv.Itoa(i), "", &val{i}, nil)
	}
	// A hot key inserted afterwards must be resident on its very next load,
	// whichever set it landed in.
	hot := &val{-1}
	c.Store("hot", "key", hot, nil)
	e, ok := c.Load("hot", "key")
	if !ok || e.V != hot {
		t.Fatal("a key stored after a cold sweep was not resident: way 0 is fossilised")
	}
	// And it survives its own set-mates being re-read, not just re-written.
	for i := 0; i < 4*sets; i++ {
		c.Load("cold"+strconv.Itoa(i), "")
	}
	if e, ok := c.Load("hot", "key"); !ok || e.V != hot {
		t.Fatal("hot key evicted by loads alone")
	}
}
