package dec

import (
	"math"

	"github.com/shopspring/decimal"
)

// decFunc is the decimal-native function pair for one UCUM special function. A name with no entry in decFuncs falls
// back through the root's float64 closures (mu.SpecialEnd.ToCanonical/FromCanonical).
type decFunc struct {
	toDec   func(v decimal.Decimal) (decimal.Decimal, error)
	fromDec func(m decimal.Decimal) (decimal.Decimal, error)
}

var (
	decTwo  = decimal.NewFromInt(2)
	decTen  = decimal.NewFromInt(10)
	decHalf = decimal.New(5, -1)
)

// decLog10 and decLog2 are derived from Ln: decimal.Decimal supplies neither a base-10 nor a base-2 logarithm of its
// own. Both stay exact on exact powers of their base, so log10(1000) is 3 and log2(8) is 3.
func decLog10(d decimal.Decimal) (decimal.Decimal, error) {
	l, err := sigLn(d, Precision+6)
	if err != nil {
		return decimal.Decimal{}, err
	}
	return sigDiv(l, decLn10, Precision+2)
}

func decLog2(d decimal.Decimal) (decimal.Decimal, error) {
	l, err := sigLn(d, Precision+6)
	if err != nil {
		return decimal.Decimal{}, err
	}
	return sigDiv(l, decLn2, Precision+2)
}

// decPow is base^exp at the package working precision.
//
// Two families of decimal method are off limits here. The plain Div and Pow methods read the mutable package-level
// variables DivisionPrecision and PowPrecisionNegativeExponent, which any other package in the process can reassign.
// And DivRound, PowWithPrecision, ExpTaylor and Ln all take a count of decimal *places* — an absolute grid — where
// this package works in significant digits, so calling them directly quantizes an intermediate at a fixed depth below
// the point and loses a digit of the result per decade of magnitude. Library code must reach them only through the
// sigDiv/sigPow/sigExp/sigLn helpers in decprec.go, which derive the place count from the operands' exponents.
func decPow(base, exp decimal.Decimal) (decimal.Decimal, error) {
	return sigPow(base, exp, Precision+6)
}

// negLog builds the decimal-native pair for a member of the "negative logarithm to a fixed base" family, x =
// -log_base(m), equivalently m = base^-x. It is used exactly when base is a power of ten, since only then is the
// divisor log10(base) exact; hpQ (base 50000) keeps the float64 fallback.
func negLog(base int64) decFunc {
	p := math.Round(math.Log10(float64(base)))
	decBase, decDiv := decimal.NewFromInt(base), decimal.NewFromInt(int64(p))
	return decFunc{
		toDec: func(v decimal.Decimal) (decimal.Decimal, error) { return decPow(decBase, v.Neg()) },
		fromDec: func(m decimal.Decimal) (decimal.Decimal, error) {
			l, err := decLog10(m)
			if err != nil {
				return decimal.Decimal{}, err
			}
			if p != 1 {
				if l, err = sigDiv(l, decDiv, Precision+2); err != nil {
					return decimal.Decimal{}, err
				}
			}
			return l.Neg(), nil
		},
	}
}

// decFuncs is indexed by the UCUM <function>/@name found in mu.UnitInfo.Definition.Function. hpQ (base 50000, not a
// power of ten), tanTimes100 and 100tan are deliberately absent: hpQ's log10(base) divisor is inexact, and
// decimal.Decimal's Atan/Tan are float64-accuracy ports at decimal cost, so the float64 fallback is strictly better
// there.
var decFuncs = map[string]decFunc{
	"ln": {
		toDec:   func(v decimal.Decimal) (decimal.Decimal, error) { return sigExp(v, Precision+6) },
		fromDec: func(m decimal.Decimal) (decimal.Decimal, error) { return sigLn(m, Precision+6) },
	},
	"lg": {
		toDec:   func(v decimal.Decimal) (decimal.Decimal, error) { return decPow(decTen, v) },
		fromDec: decLog10,
	},
	"lgTimes2": {
		toDec: func(v decimal.Decimal) (decimal.Decimal, error) {
			// Halving by multiplication is exact and keeps the exponent short; DivRound would pad the coefficient out
			// to its place count first, which sigPow would then have to strip back off.
			return decPow(decTen, v.Mul(decHalf))
		},
		fromDec: func(m decimal.Decimal) (decimal.Decimal, error) {
			l, err := decLog10(m)
			if err != nil {
				return decimal.Decimal{}, err
			}
			return l.Mul(decTwo), nil
		},
	},
	"ld": {
		toDec:   func(v decimal.Decimal) (decimal.Decimal, error) { return decPow(decTwo, v) },
		fromDec: decLog2,
	},

	// Negative-logarithm family: pH and homeopathic potencies
	"pH":  negLog(10),
	"hpX": negLog(10),
	"hpC": negLog(100),
	"hpM": negLog(1000),

	"sqrt": {
		toDec:   func(v decimal.Decimal) (decimal.Decimal, error) { return v.Mul(v), nil },
		fromDec: func(m decimal.Decimal) (decimal.Decimal, error) { return decPow(m, decHalf) },
	},
}
