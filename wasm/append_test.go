package wasm

import (
	"math/big"
	"testing"

	"gotest.tools/v3/assert"
)

// TestAppendConvertEquivalence pins the contract AppendConvert exists to keep: its appended bytes are byte-identical to
// Convert's returned string.
func TestAppendConvertEquivalence(t *testing.T) {
	cases := []struct {
		format          Format
		value, from, to string
	}{
		{Float64, "1", "kg", "[lb_av]"},
		{Float64, "37.5", "Cel", "[degF]"},
		{Float64, "2", "B[W]", "W"},
		{Rat, "1", "kg", "[lb_av]"},
		{Rat, "3/2", "m", "cm"},
		{Rat, "-5", "m", "cm"},
		{Rat, "0", "m", "cm"},
		{Decimal, "1", "m", "cm"},
		{Decimal, "100", "Cel", "[degF]"},
		{Decimal, "2", "B[W]", "W"},
	}
	for _, c := range cases {
		want, err := Convert(c.format, false, c.value, c.from, c.to)
		assert.NilError(t, err, "Convert(%q, %q, %q)", c.value, c.from, c.to)
		got, err := AppendConvert(nil, c.format, false, c.value, c.from, c.to)
		assert.NilError(t, err, "AppendConvert(%q, %q, %q)", c.value, c.from, c.to)
		assert.Check(t, string(got) == want,
			"format %d (%q, %q, %q): AppendConvert = %q, Convert = %q", c.format, c.value, c.from, c.to, got, want)

		// Append semantics: existing contents are preserved.
		pre, err := AppendConvert([]byte("prefix:"), c.format, false, c.value, c.from, c.to)
		assert.NilError(t, err)
		assert.Check(t, string(pre) == "prefix:"+want,
			"format %d (%q, %q, %q): with prefix = %q, want %q", c.format, c.value, c.from, c.to, pre, "prefix:"+want)
	}
}

// TestAppendRat pins appendRat to RatString across the shapes a conversion produces: integer results render bare,
// fractions as num/den, signs live in the numerator, zero is "0".
func TestAppendRat(t *testing.T) {
	for _, in := range []string{"4", "3/2", "-7/4", "-5", "0", "4/2"} {
		r, ok := new(big.Rat).SetString(in)
		assert.Assert(t, ok, "SetString(%q)", in)
		got := string(appendRat(nil, r))
		assert.Check(t, got == r.RatString(), "appendRat(%s) = %q, RatString = %q", in, got, r.RatString())
	}
}
