package apd

import (
	"math/big"

	"github.com/cockroachdb/apd/v3"
)

// ctxFinal rounds to Precision significant digits; it is the last step of every conversion. ctxGuard carries a few
// digits past Precision for intermediate quotients and transcendental evaluations, so that the final rounding, not an
// intermediate result, is what sets the result's accuracy. Both round half away from zero, matching the dec package's
// Round.
//
// BaseContext's DefaultTraps turn InvalidOperation, Overflow and friends into errors while leaving Inexact/Rounded as
// flags, which is exactly the distinction Convert wants: domain failures are errors, rounding is not.
var (
	ctxFinal = guardContext(Precision)
	ctxGuard = guardContext(Precision + 6)
	// ctxExact never rounds: linear conversions multiply and add exactly, so
	// that the single final Round — not an intermediate — sets the result's
	// accuracy, matching the dec package's exact Mul/Add.
	ctxExact = guardContext(0)
)

func guardContext(p uint32) *apd.Context {
	return &apd.Context{
		Precision:   p,
		MaxExponent: apd.MaxExponent,
		MinExponent: apd.MinExponent,
		Traps:       apd.DefaultTraps,
		Rounding:    apd.RoundHalfUp,
	}
}

// ratToDecimal converts an exact rational to an apd.Decimal, correctly rounded to Precision significant digits. An
// integral factor divides exactly, keeping all its digits instead of being rounded down — large exact factors such as
// Avogadro's number stay exact.
func ratToDecimal(r *big.Rat) *apd.Decimal {
	d := new(apd.Decimal)
	if r.Sign() == 0 {
		return d
	}
	num := new(apd.Decimal)
	num.Coeff.SetMathBigInt(new(big.Int).Abs(r.Num()))
	num.Negative = r.Sign() < 0
	denom := new(apd.Decimal)
	denom.Coeff.SetMathBigInt(r.Denom())
	// Quo is exact whenever the quotient terminates within the guard
	// precision, so integer factors (denominator 1) lose nothing here.
	if _, err := ctxGuard.Quo(d, num, denom); err != nil {
		// Only a trap condition can surface here, and none can arise from
		// dividing two finite UCUM rationals.
		panic(err)
	}
	_, err := ctxFinal.Round(d, d)
	if err != nil {
		panic(err)
	}
	// Quo pads the coefficient out to the guard precision with trailing
	// zeros; strip them so constants keep their natural form.
	d.Reduce(d)
	return d
}
