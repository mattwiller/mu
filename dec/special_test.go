package dec

import (
	"testing"

	"github.com/mattwiller/mu"
	"github.com/shopspring/decimal"
	"gotest.tools/v3/assert"
)

func TestSpecialsDecimal(t *testing.T) {
	// Native decimal path for lg: 20 dB = ratio 100
	cv, err := NewConverter("dB", "1")
	assert.NilError(t, err)
	got, err := cv.Convert(decimal.New(20, 0))
	assert.NilError(t, err)
	assert.Equal(t, got.Cmp(decimal.New(100, 0)), 0, "20 dB -> 1 = %s, want 100", got)

	// sqrt has a native decimal path
	cv, err = NewConverter("[m/s2/Hz^(1/2)]", "m2/s4/Hz")
	assert.NilError(t, err)
	got, err = cv.Convert(decimal.New(3, 0))
	assert.NilError(t, err)
	assert.Equal(t, got.Cmp(decimal.New(9, 0)), 0, "3 [m/s2/Hz^(1/2)] -> m2/s4/Hz = %s, want 9", got)

	// ld, the base-2 pair, is the only native function the other tests never reach: 8 bit_s = 256, and back. Both
	// directions must stay exact on exact powers of two.
	cv, err = NewConverter("bit_s", "1")
	assert.NilError(t, err)
	got, err = cv.Convert(decimal.New(8, 0))
	assert.NilError(t, err)
	assert.Equal(t, got.Cmp(decimal.New(256, 0)), 0, "8 bit_s -> 1 = %s, want 256", got)

	cv, err = NewConverter("1", "bit_s")
	assert.NilError(t, err)
	got, err = cv.Convert(decimal.New(256, 0))
	assert.NilError(t, err)
	assert.Equal(t, got.Cmp(decimal.New(8, 0)), 0, "256 1 -> bit_s = %s, want 8", got)
}

// TestDecFuncsCoverTable guards against decFuncs and the UCUM table drifting apart: every special function the embedded
// units declare must either have a decimal-native pair or convert successfully through the float64 fallback. It is the
// safety net for the negLog base constants being written down in both packages.
func TestDecFuncsCoverTable(t *testing.T) {
	seen := make(map[string]bool)
	for _, info := range mu.Units() {
		name := info.Definition.Function
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		if _, ok := decFuncs[name]; ok {
			continue
		}
		// No decimal-native pair: the unit must still convert through the
		// float64 fallback. Affine functions (the temperature scales) are
		// linear and never reach specialSide, so skip them.
		if name == "Cel" || name == "degF" || name == "degRe" {
			continue
		}
		cv, err := NewConverter(info.Code, info.Definition.FunctionUnit)
		if !assert.Check(t, err == nil, "NewConverter(%q, %q): %v", info.Code, info.Definition.FunctionUnit, err) {
			continue
		}
		_, err = cv.Convert(decimal.New(2, 0))
		assert.Check(t, err == nil, "%s (%s): float64 fallback broken: %v", info.Code, name, err)
	}
}
