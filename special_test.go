package mu

import (
	"math"
	"testing"

	"gotest.tools/v3/assert"
	"gotest.tools/v3/assert/cmp"
)

func TestSpecialsTemperature(t *testing.T) {
	cases := []struct {
		x        float64
		from, to string
		want     float64
	}{
		{32, "[degF]", "Cel", 0},
		{0, "Cel", "K", 273.15},
		{-40, "[degF]", "Cel", -40},
		{273.15, "K", "Cel", 0},
		{0, "[degRe]", "K", 273.15},
	}
	for _, c := range cases {
		got, err := Convert(c.x, c.from, c.to)
		if !assert.Check(t, cmp.Nil(err), "Convert(%v, %q, %q)", c.x, c.from, c.to) {
			continue
		}
		d := relDiff(got, c.want)
		assert.Check(t, d <= 1e-12, "Convert(%v, %q, %q) = %v, want %v", c.x, c.from, c.to, got, c.want)
	}
}

func TestSpecialsLogLevels(t *testing.T) {
	cases := []struct {
		x        float64
		from, to string
		want     float64
		tol      float64
	}{
		{20, "dB", "1", 100, 1e-12}, // dB = 0.1 B; 10^(0.1*20) = 100
		{1, "B", "1", 10, 1e-12},
		{2, "B", "dB", 20, 1e-12}, // special to prefixed special
		{1, "Np", "1", math.E, 1e-12},
		{1, "Np", "B", 1 / math.Log(10), 1e-12},
		{8, "bit_s", "1", 256, 1e-12},
		// Dimensioned log units: gamma carries value and dimension.
		{3, "B[W]", "W", 1000, 1e-12}, // 10^3 W
		{3, "B[kW]", "W", 1e6, 1e-9},
		{2, "B[V]", "V", 10, 1e-12}, // lgTimes2: 10^(2/2) V
		{2, "B[mV]", "V", 0.01, 1e-12},
		{2, "B[uV]", "V", 1e-5, 1e-12},
		{2, "B[10.nV]", "nV", 100, 1e-11},  // function value 10: 10^1 * 10 nV
		{2, "B[SPL]", "Pa", 2e-4, 1e-10},   // function value 2: 10^1 * 2e-5 Pa
		{20, "dB[SPL]", "Pa", 2e-4, 1e-10}, // prefixed dimensioned special
		{7, "[pH]", "mol/L", 1e-7, 1e-12},
		{7, "[pH]", "mmol/L", 1e-4, 1e-10},
		{1, "[p'diop]", "rad", math.Atan(0.01), 1e-12},
		{1, "%[slope]", "deg", math.Atan(0.01) * 180 / math.Pi, 1e-9},
		{3, "[m/s2/Hz^(1/2)]", "m2/s4/Hz", 9, 1e-12},
		{2, "[hp'_X]", "1", 0.01, 1e-12},
		{2, "[hp'_C]", "1", 0.0001, 1e-12},
		{2, "[hp'_M]", "1", 1e-6, 1e-12},
		{2, "[hp'_Q]", "1", 4e-10, 1e-9},
	}
	for _, c := range cases {
		got, err := Convert(c.x, c.from, c.to)
		if !assert.Check(t, cmp.Nil(err), "Convert(%v, %q, %q)", c.x, c.from, c.to) {
			continue
		}
		d := relDiff(got, c.want)
		assert.Check(t, d <= c.tol, "Convert(%v, %q, %q) = %v, want %v (rel diff %g)", c.x, c.from, c.to, got, c.want, d)
	}
}

func TestSpecialsRoundTrip(t *testing.T) {
	cases := [][2]string{
		{"dB", "1"},
		{"Np", "1"},
		{"bit_s", "1"},
		{"B[W]", "W"},
		{"B[SPL]", "Pa"},
		{"[pH]", "mol/L"},
		{"[p'diop]", "rad"},
		{"[m/s2/Hz^(1/2)]", "m2/s4/Hz"},
	}
	for _, c := range cases {
		fwd, err := NewConverter(c[0], c[1])
		if !assert.Check(t, cmp.Nil(err), "%s -> %s", c[0], c[1]) {
			continue
		}
		back, err := NewConverter(c[1], c[0])
		if !assert.Check(t, cmp.Nil(err), "%s -> %s", c[1], c[0]) {
			continue
		}
		x := 2.5
		f, err := fwd.Float64(x)
		assert.NilError(t, err, "%s -> %s", c[0], c[1])
		rt, err := back.Float64(f)
		assert.NilError(t, err, "%s -> %s", c[1], c[0])
		d := relDiff(rt, x)
		assert.Check(t, d <= 1e-9, "%s -> %s round trip: got %v, want %v", c[0], c[1], rt, x)
	}
}

func TestSpecialDomainError(t *testing.T) {
	// log10 of a negative magnitude is a domain error: NaN result plus an
	// error wrapping ErrRange.
	cv, err := NewConverter("W", "B[W]")
	assert.NilError(t, err)
	got, err := cv.Float64(-1)
	assert.Assert(t, math.IsNaN(got), "-1 W -> B[W] = %v, want NaN", got)
	assert.Check(t, cmp.ErrorIs(err, ErrRange), "-1 W -> B[W]: err = %v, want ErrRange", err)
}
