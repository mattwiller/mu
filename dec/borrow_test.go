package dec

// Borrow-safety regression test, mirroring the root package's: this cache retains its (from, to) keys, so borrowed keys
// must be cloned on a miss.

import (
	"testing"
	"unsafe"

	"github.com/shopspring/decimal"
	"gotest.tools/v3/assert"
)

func TestBorrowConverter(t *testing.T) {
	bufF := []byte("m")
	bufT := []byte("cm")
	s := &modeState{}
	c1, err := s.converter(unsafe.String(&bufF[0], 1), unsafe.String(&bufT[0], 2))
	assert.NilError(t, err)

	copy(bufF, "X") // scribble the borrows
	copy(bufT, "XX")

	c2, err := s.converter("m", "cm")
	assert.NilError(t, err)
	assert.Check(t, c2 == c1, "converter cache key retained the borrow: lookup missed after scribble")
	d, err := c2.Convert(decimal.NewFromInt(1))
	assert.NilError(t, err)
	assert.Check(t, d.String() == "100", "got %s, want 100", d.String())
}
