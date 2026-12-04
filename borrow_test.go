package mu

// Borrow-safety regression tests. The wasm shim (wasm/cmd/muwasm) passes argument strings that alias its input buffer —
// valid only for the duration of the call. The miss boundaries in case_mode.go clone before anything can retain them.
// Each test borrows a string over a scratch buffer, forces a cache miss on a fresh modeState, then scribbles the
// buffer: if any retention site kept the borrow instead of the clone, the cached value is now corrupted.

import (
	"errors"
	"testing"
	"unsafe"

	"gotest.tools/v3/assert"
)

// borrow returns a string aliasing buf's contents, exactly what the wasm shim does.
func borrow(buf []byte) string {
	return unsafe.String(&buf[0], len(buf))
}

// TestBorrowUnit covers the unit path: a borrowed code must not leak into Unit.code or the unit cache key.
func TestBorrowUnit(t *testing.T) {
	buf := []byte("kg.m/s2")
	s := &modeState{}
	u, err := s.lookup(borrow(buf))
	assert.NilError(t, err)

	copy(buf, "XXXXXXX") // scribble the borrow

	assert.Check(t, u.String() == "kg.m/s2", "Unit.code retained the borrow: %q", u.String())
	// The real string must still hit the cache: a corrupted key would miss
	// and rebuild, returning a different *Unit.
	u2, err := s.lookup("kg.m/s2")
	assert.NilError(t, err)
	assert.Check(t, u2 == u, "unit cache key retained the borrow: lookup missed after scribble")
}

// TestBorrowParseError covers the error path: ParseError.Code is public, and negative results are cached, so a borrowed
// invalid code must be cloned too.
func TestBorrowParseError(t *testing.T) {
	buf := []byte("zz-nope")
	s := &modeState{}
	_, err := s.lookup(borrow(buf))
	assert.Assert(t, err != nil)

	copy(buf, "XXXXXXX") // scribble the borrow

	var pe *ParseError
	assert.Assert(t, errors.As(err, &pe))
	assert.Check(t, pe.Code == "zz-nope", "ParseError.Code retained the borrow: %q", pe.Code)
	_, err2 := s.lookup("zz-nope")
	assert.Check(t, err2 == err, "unit cache negative key retained the borrow: lookup missed after scribble")
}

// TestBorrowConverter covers the converter path: the (from, to) pair must not leak into the converter cache keys.
func TestBorrowConverter(t *testing.T) {
	bufF := []byte("kg")
	bufT := []byte("[lb_av]")
	s := &modeState{}
	c1, err := s.converter(borrow(bufF), borrow(bufT))
	assert.NilError(t, err)

	copy(bufF, "XX") // scribble the borrows
	copy(bufT, "XXXXXXX")

	c2, err := s.converter("kg", "[lb_av]")
	assert.NilError(t, err)
	assert.Check(t, c2 == c1, "converter cache key retained the borrow: lookup missed after scribble")
	got, err := c2.Float64(1)
	assert.NilError(t, err)
	assert.Assert(t, relDiff(got, 2.2046226218487757) <= 1e-12, "got %v", got)
}
