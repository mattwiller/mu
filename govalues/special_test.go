package govalues

import (
	"testing"

	"github.com/govalues/decimal"
	"github.com/mattwiller/mu"
	"gotest.tools/v3/assert"
	"gotest.tools/v3/assert/cmp"
)

func TestSpecialsDecimal(t *testing.T) {
	for _, c := range []struct {
		x, from, to, want string
	}{
		{"20", "dB", "1", "100"},
		{"100", "1", "dB", "20"},
		{"3", "[m/s2/Hz^(1/2)]", "m2/s4/Hz", "9"},
		{"9", "m2/s4/Hz", "[m/s2/Hz^(1/2)]", "3"},
		{"8", "bit_s", "1", "256"},
		{"256", "1", "bit_s", "8"},
		{"7", "[pH]", "mol/l", "0.0000001"},
		{"0.0000001", "mol/l", "[pH]", "7"},
		{"0.0000000000000000001", "1", "[hp'_X]", "19"},
		{"19", "[hp'_X]", "1", "0.0000000000000000001"},
		{"0.0000000000000000001", "1", "B", "-19"},
		{"-19", "B", "1", "0.0000000000000000001"},
		// Native evaluation keeps digits float64 cannot: e, sqrt(10), and logarithms of arguments within 1e-17 of 1.
		{"1", "Np", "1", "2.718281828459045235"},
		{"2.5", "B", "1", "316.2277660168379332"},
		{"3", "B[V]", "V", "31.62277660168379332"},
		{"5", "1", "Np", "1.609437912434100375"},
		{"2", "[hp'_M]", "1", "0.000001"},
		{"-3", "[hp'_C]", "1", "1000000"},
		{"1.000000000000000001", "1", "Np", "0.000000000000000001"},
		{"1.000000000000000001", "1", "B", "0.0000000000000000004"},
		// The canonical value between the ends is out of range on its own; only the result must fit.
		{"20", "B[W]", "TW", "100000000"},
		{"-22", "B[W]", "pW", "0.0000000001"},
		{"0.0000000001", "pW", "B[W]", "-22"},
		{"25", "[pH]", "fmol/l", "0.0000000001"},
	} {
		t.Run(c.x+" "+c.from+" -> "+c.to, func(t *testing.T) {
			got, err := Convert(decimal.MustParse(c.x), c.from, c.to)
			assert.NilError(t, err)
			assert.Equal(t, got.Cmp(decimal.MustParse(c.want)), 0, "got %s, want %s", got, c.want)
		})
	}
}

func TestSpecialRange(t *testing.T) {
	for _, c := range []struct {
		x, from, to string
	}{
		{"19", "B", "1"},  // 1E19 overflows
		{"-20", "B", "1"}, // 1E-20 rounds to zero
		{"0.0000000000000000001", "[m/s2/Hz^(1/2)]", "m2/s4/Hz"}, // square underflows
		// float64 itself underflows to zero
		{"-330", "B", "1"},
		{"-800", "Np", "1"},
		{"400", "[pH]", "mol/l"},
		{"400", "[hp'_Q]", "1"},
	} {
		d, err := Convert(decimal.MustParse(c.x), c.from, c.to)
		assert.Check(t, cmp.ErrorIs(err, mu.ErrRange), "%s %s -> %s: got %s, %v", c.x, c.from, c.to, d, err)
	}
}

func TestSpecialNonFinite(t *testing.T) {
	for _, c := range []struct{ from, to string }{
		{"1", "B"},
		{"1", "Np"},
		{"1", "bit_s"},
		{"mol/l", "[pH]"},
		{"1", "[hp'_X]"},
		{"1", "[hp'_Q]"},
	} {
		d, err := Convert(decimal.Zero, c.from, c.to)
		assert.Check(t, cmp.ErrorIs(err, mu.ErrRange),
			"0 %s -> %s: expected ErrRange, got %s, %v", c.from, c.to, d, err)
	}
	d, err := Convert(decimal.NegOne, "1", "[hp'_Q]")
	assert.Check(t, cmp.ErrorIs(err, mu.ErrRange), "expected ErrRange, got %s, %v", d, err)
}

// TestFuncsCoverTable guards against the function map and UCUM table drifting apart: every special function must
// either have a native pair or convert successfully through the float64 fallback.
func TestFuncsCoverTable(t *testing.T) {
	seen := make(map[string]bool)
	for _, info := range mu.Units() {
		name := info.Definition.Function
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		if _, ok := govaluesFuncs[name]; ok {
			continue
		}
		if name == "Cel" || name == "degF" || name == "degRe" {
			continue
		}
		cv, err := NewConverter(info.Code, info.Definition.FunctionUnit)
		if !assert.Check(t, err == nil, "NewConverter(%q, %q): %v", info.Code, info.Definition.FunctionUnit, err) {
			continue
		}
		_, err = cv.Convert(decimal.Two)
		assert.Check(t, err == nil, "%s (%s): float64 fallback broken: %v", info.Code, name, err)
	}
}
