package govalues

// Borrow-safety regression test: this cache retains its (from, to) keys, so borrowed keys must be cloned on a miss.

import (
	"testing"
	"unsafe"

	"github.com/govalues/decimal"
	"gotest.tools/v3/assert"
)

func TestBorrowConverter(t *testing.T) {
	bufF := []byte("m")
	bufT := []byte("cm")
	s := &modeState{}
	c1, err := s.converter(unsafe.String(&bufF[0], 1), unsafe.String(&bufT[0], 2))
	assert.NilError(t, err)

	copy(bufF, "X")
	copy(bufT, "XX")

	c2, err := s.converter("m", "cm")
	assert.NilError(t, err)
	assert.Check(t, c2 == c1, "converter cache key retained the borrow: lookup missed after scribble")
	d, err := c2.Convert(decimal.One)
	assert.NilError(t, err)
	assert.Equal(t, d.Cmp(decimal.Hundred), 0)
}
