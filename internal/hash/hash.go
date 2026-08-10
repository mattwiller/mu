// Package hash holds the string hashing behind the caches of mu, mu/dec and mu/apd. It lives in internal so those
// packages share one implementation without exporting it.
package hash

import (
	"crypto/rand"
	"encoding/binary"
	"math/bits"
)

// FNV-style hash over 8-byte words, seeded per process. Unit codes are short (1–12 bytes), so one inlined
// word-at-a-time mix beats maphash's AES round-trip. Seeding is enough protection here: the caches are fixed-size and
// set-associative, so adversarial collisions cost a rebuilt entry, not O(n) chaining, and no key can hold a slot
// against the traffic that follows it.

var seed = newSeed() // per-process seed protects against adversarial collisions

func newSeed() uint64 {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return 0xcbf29ce484222325 // FNV offset basis, if crypto/rand fails
	}
	return binary.LittleEndian.Uint64(b[:])
}

const fnvPrime = 0x100000001b3

// Pair hashes the (a, b) key of a cache.
//
// Single-string keys pass "" as b. That case skips the second hash rather than mixing in a constant: it is the unit
// cache's whole hot path, and folding a constant in costs it two multiplies and a rotate for no added spread. The
// branch is free on the pair path, where b is never empty and the prediction never flips.
func Pair(a, b string) uint64 {
	ha := hashString(seed, a)
	if b == "" {
		return fmix64(ha)
	}
	hb := hashString(seed^fnvPrime, b)
	return fmix64(ha ^ bits.RotateLeft64(hb, 31))
}

func hashString(h uint64, s string) uint64 {
	h = (h ^ uint64(len(s))) * fnvPrime
	for len(s) >= 8 {
		var w [8]byte
		copy(w[:], s[:8]) // fixed size: direct loads, no memmove call
		h = (h ^ binary.LittleEndian.Uint64(w[:])) * fnvPrime
		s = s[8:]
	}

	var tail uint64
	for i := 0; i < len(s); i++ {
		tail |= uint64(s[i]) << (8 * uint(i))
	}
	return (h ^ tail) * fnvPrime
}

// fmix64 is murmur3's finalizer. hashString ends on a multiply by fnvPrime, whose carries travel towards the high bits
// only, so without this the low bits the caches mask depend on little more than the first two bytes of each absorbed
// word.
func fmix64(h uint64) uint64 {
	h ^= h >> 33
	h *= 0xff51afd7ed558ccd
	h ^= h >> 33
	h *= 0xc4ceb9fe1a85ec53
	h ^= h >> 33
	return h
}
