package govalues

import "github.com/govalues/decimal"

// govaluesFunc is the decimal-native function pair for one UCUM special function. A name with no entry falls back
// through the root's float64 closures. Functions are responsible for their own domain and underflow checks.
type govaluesFunc struct {
	toDec   func(v decimal.Decimal) (decimal.Decimal, error)
	fromDec func(m decimal.Decimal) (decimal.Decimal, error)

	// wide marks an exponential/logarithm pair: its canonical value can fall outside decimal's range (10^20, 10^-25)
	// even when the conversion's result fits, so a failed decimal evaluation is retried through the float64 closures.
	wide bool
}

var (
	decTen     = decimal.MustNew(10, 0)
	decHundred = decimal.MustNew(100, 0)
	decThou    = decimal.MustNew(1000, 0)
	decHalf    = decimal.MustNew(5, 1)
)

// expResult checks the result of an exponential. An exponential is never zero, so a zero result is a nonzero value
// rounded away.
func expResult(d decimal.Decimal, err error) (decimal.Decimal, error) {
	if err != nil {
		return decimal.Decimal{}, rangeError(err)
	}
	if d.IsZero() {
		return decimal.Decimal{}, rangeError(errUnderflow)
	}
	return d, nil
}

// logResult checks the result of a logarithm of m. A logarithm is zero only at 1, so any other zero result is a
// nonzero value rounded away.
func logResult(m, d decimal.Decimal, err error) (decimal.Decimal, error) {
	if err != nil {
		return decimal.Decimal{}, rangeError(err)
	}
	if d.IsZero() && m.Cmp(decimal.One) != 0 {
		return decimal.Decimal{}, rangeError(errUnderflow)
	}
	return d, nil
}

func decExp(v decimal.Decimal) (decimal.Decimal, error) { return expResult(v.Exp()) }

func decLog(m decimal.Decimal) (decimal.Decimal, error) {
	d, err := m.Log()
	return logResult(m, d, err)
}

func decLog10(m decimal.Decimal) (decimal.Decimal, error) {
	d, err := m.Log10()
	return logResult(m, d, err)
}

func decLog2(m decimal.Decimal) (decimal.Decimal, error) {
	d, err := m.Log2()
	return logResult(m, d, err)
}

// decPow is base^v.
func decPow(base, v decimal.Decimal) (decimal.Decimal, error) { return expResult(base.Pow(v)) }

// negLog builds the decimal-native pair for a member of the "negative logarithm to a fixed base" family, x =
// -log_base(m), equivalently m = base^-x. It is used exactly when base is a power of ten, since only then is the
// divisor log10(base) an integer; hpQ (base 50000) keeps the float64 fallback.
func negLog(base, p decimal.Decimal) govaluesFunc {
	return govaluesFunc{
		toDec: func(v decimal.Decimal) (decimal.Decimal, error) { return decPow(base, v.Neg()) },
		fromDec: func(m decimal.Decimal) (decimal.Decimal, error) {
			l, err := decLog10(m)
			if err != nil {
				return decimal.Decimal{}, err
			}
			if l, err = l.Quo(p); err != nil {
				return decimal.Decimal{}, rangeError(err)
			}
			return l.Neg(), nil
		},
		wide: true,
	}
}

// govaluesFuncs is indexed by the UCUM function name. hpQ (base 50000, not a power of ten) and the tangent functions
// are deliberately absent and keep the float64 fallback.
var govaluesFuncs = map[string]govaluesFunc{
	"ln": {toDec: decExp, fromDec: decLog, wide: true},
	"lg": {
		toDec:   func(v decimal.Decimal) (decimal.Decimal, error) { return decPow(decTen, v) },
		fromDec: decLog10,
		wide:    true,
	},
	"lgTimes2": {
		toDec: func(v decimal.Decimal) (decimal.Decimal, error) {
			h, err := v.Mul(decHalf)
			if err != nil {
				return decimal.Decimal{}, rangeError(err)
			}
			return decPow(decTen, h)
		},
		fromDec: func(m decimal.Decimal) (decimal.Decimal, error) {
			l, err := decLog10(m)
			if err != nil {
				return decimal.Decimal{}, err
			}
			l, err = l.Mul(decimal.Two)
			if err != nil {
				return decimal.Decimal{}, rangeError(err)
			}
			return l, nil
		},
		wide: true,
	},
	"ld": {
		toDec:   func(v decimal.Decimal) (decimal.Decimal, error) { return decPow(decimal.Two, v) },
		fromDec: decLog2,
		wide:    true,
	},

	// Negative-logarithm family: pH and homeopathic potencies
	"pH":  negLog(decTen, decimal.One),
	"hpX": negLog(decTen, decimal.One),
	"hpC": negLog(decHundred, decimal.Two),
	"hpM": negLog(decThou, decimal.MustNew(3, 0)),

	"sqrt": {
		toDec: func(v decimal.Decimal) (decimal.Decimal, error) {
			return checkedMul(v, v)
		},
		fromDec: func(m decimal.Decimal) (decimal.Decimal, error) {
			d, err := m.Sqrt()
			if err != nil {
				return decimal.Decimal{}, rangeError(err)
			}
			return d, nil
		},
	},
}
