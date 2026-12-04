package govalues

import (
	"math/big"
	"testing"

	"github.com/mattwiller/mu"
	"gotest.tools/v3/assert"
	"gotest.tools/v3/assert/cmp"
)

func TestRatToDecimal(t *testing.T) {
	for _, c := range []struct {
		rat, want string
	}{
		{"1/7", "0.1428571428571428571"},
		{"9999999999999999999", "9999999999999999999"},
		{"0.0000000000000000001", "0.0000000000000000001"},
		{"0.00000000000000000006", "0.0000000000000000001"},
		// Exact ties round to an even last digit.
		{"1.2345678901234567885", "1.234567890123456788"},
		{"1.2345678901234567875", "1.234567890123456788"},
		{"0.00000000000000000015", "0.0000000000000000002"},
		// Exact values carry no padding zeros, including after a carry into a new digit.
		{"100", "100"},
		{"1/100", "0.01"},
		{"0.99999999999999999995", "1"},
		// Coefficients above MaxInt64: split at the decimal point, or parsed at scale 0.
		{"-93.97940008672037609", "-93.97940008672037609"},
		{"9.50000000000000000050", "9.5"},
		{"9999999999999999999.4", "9999999999999999999"},
	} {
		r, ok := new(big.Rat).SetString(c.rat)
		assert.Assert(t, ok, "bad test rational %q", c.rat)
		got, err := ratToDecimal(r, "value")
		assert.NilError(t, err, "ratToDecimal(%s)", c.rat)
		assert.Equal(t, got.String(), c.want, "ratToDecimal(%s)", c.rat)
	}
}

func TestRatToDecimalRange(t *testing.T) {
	for _, s := range []string{
		"10000000000000000000",
		"602214076000000000000000",
		"0.00000000000000000001",
		"0.00000000000000000004",
		"0.00000000000000000005", // exactly half the minimum quantum: ties to even zero
	} {
		r, ok := new(big.Rat).SetString(s)
		assert.Assert(t, ok)
		d, err := ratToDecimal(r, "value")
		assert.Check(t, cmp.ErrorIs(err, mu.ErrRange), "ratToDecimal(%s) = %s, %v", s, d, err)
	}
}
