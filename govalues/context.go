package govalues

import (
	"errors"
	"math"
	"math/big"

	"github.com/govalues/decimal"
)

// ratToDecimal converts an exact rational to a decimal.Decimal, correctly rounded to Precision significant digits, with
// trailing zeros trimmed. Rounding the integer quotient directly avoids double rounding and implements decimal's
// half-to-even rule exactly. subject names the value in range errors.
func ratToDecimal(r *big.Rat, subject string) (decimal.Decimal, error) {
	if r.Sign() == 0 {
		return decimal.Zero, nil
	}
	exp := ratExp10(r)
	if exp >= Precision {
		return decimal.Decimal{}, rangeError(errors.New(subject + " out of range"))
	}
	// Below 1E-20 every value rounds to zero. At 1E-20's exponent, values at least 5E-20 can still round to 1E-19.
	if exp < -decimal.MaxScale-1 {
		return decimal.Decimal{}, rangeError(errors.New(subject + " rounded to zero"))
	}

	scale := Precision - exp - 1
	if scale > decimal.MaxScale {
		scale = decimal.MaxScale
	}
	pow := pow10(scale)
	n := new(big.Int).Mul(r.Num(), pow)
	n.Abs(n)
	q, rem := new(big.Int), new(big.Int)
	q.QuoRem(n, r.Denom(), rem)
	switch rem.Lsh(rem, 1).Cmp(r.Denom()) {
	case 1:
		q.Add(q, big.NewInt(1))
	case 0:
		if q.Bit(0) != 0 {
			q.Add(q, big.NewInt(1))
		}
	}
	if q.Sign() == 0 {
		return decimal.Decimal{}, rangeError(errors.New(subject + " rounded to zero"))
	}
	// q is |r| rounded to scale places and has at most Precision digits, plus one after a carry to 10^Precision.
	var d decimal.Decimal
	var err error
	switch {
	case q.IsInt64():
		d, err = decimal.New(q.Int64(), scale)
	case q.IsUint64() && scale > 0:
		// Above MaxInt64 the coefficient still fits uint64; split at the decimal point so each part fits int64. The
		// recombination has at most Precision digits, so it is exact.
		u, p := q.Uint64(), pow10Table[scale].Uint64()
		d, err = decimal.NewFromInt64(int64(u/p), int64(u%p), scale)
	default:
		// Formatting is exact. Parse rounds only a carry to 10^Precision, which drops a trailing zero exactly.
		d, err = decimal.Parse(new(big.Rat).SetFrac(q, pow).FloatString(scale))
	}
	if err != nil {
		return decimal.Decimal{}, rangeError(err)
	}
	if r.Sign() < 0 {
		d = d.Neg()
	}
	return d.Trim(0), nil
}

// pow10Table holds 10^0 through 10^(MaxScale+1), covering every decimal scale and the comparisons near decimal's range.
var pow10Table = func() (t [decimal.MaxScale + 2]*big.Int) {
	ten := big.NewInt(10)
	t[0] = big.NewInt(1)
	for i := 1; i < len(t); i++ {
		t[i] = new(big.Int).Mul(t[i-1], ten)
	}
	return t
}()

// pow10 returns 10^n for n >= 0. Small powers come from a shared table: callers must not modify the result.
func pow10(n int) *big.Int {
	if n < len(pow10Table) {
		return pow10Table[n]
	}
	return new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(n)), nil)
}

// log10Of2 is log10(2).
const log10Of2 = 0.301029995663981195213738894724493026768189881462108541310

// ratExp10 returns floor(log10(|r|)) for a nonzero r. With d the bit-length difference of numerator and denominator,
// 2^(d-1) < |r| < 2^(d+1), so floor((d-1)*log10(2)) is at most the exponent and at least one less than it.
func ratExp10(r *big.Rat) int {
	e := int(math.Floor(float64(r.Num().BitLen()-r.Denom().BitLen()-1) * log10Of2))
	if cmpPow10(r, e+1) >= 0 {
		e++
	}
	return e
}

// cmpPow10 compares |r| with 10^e exactly, cross-multiplying instead of building the power as a rational.
func cmpPow10(r *big.Rat, e int) int {
	if e >= 0 {
		return r.Num().CmpAbs(new(big.Int).Mul(r.Denom(), pow10(e)))
	}
	return new(big.Int).Mul(r.Num(), pow10(-e)).CmpAbs(r.Denom())
}
