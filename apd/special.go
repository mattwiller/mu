package apd

import (
	"math"

	"github.com/cockroachdb/apd/v3"
)

// apdFunc is the decimal-native function pair for one UCUM special function. A name with no entry in apdFuncs falls
// back through the root's float64 closures (mu.SpecialEnd.ToCanonical/FromCanonical). Both directions run at guard
// precision, a few digits past Precision.
type apdFunc struct {
	toApd   func(v *apd.Decimal) (*apd.Decimal, error)
	fromApd func(m *apd.Decimal) (*apd.Decimal, error)
}

var (
	apdTwo = apd.New(2, 0)
	apdTen = apd.New(10, 0)
)

// apdLn2 is the divisor of the derived base-2 logarithm, computed to more than Precision digits so it is never the
// limiting error term. apd supplies a native Log10 but no Log2.
var apdLn2 = func() *apd.Decimal {
	d := new(apd.Decimal)
	if _, err := ctxGuard.Ln(d, apdTwo); err != nil {
		panic(err)
	}
	return d
}()

// pow and log10 evaluate at guard precision; errors are trapped conditions and are wrapped as mu.ErrRange by the
// caller.
func pow(base, exp *apd.Decimal) (*apd.Decimal, error) {
	d := new(apd.Decimal)
	_, err := ctxGuard.Pow(d, base, exp)
	return d, err
}

func log10(d *apd.Decimal) (*apd.Decimal, error) {
	l := new(apd.Decimal)
	_, err := ctxGuard.Log10(l, d)
	return l, err
}

// negLog builds the decimal-native pair for a member of the "negative logarithm to a fixed base" family, x =
// -log_base(m), equivalently m = base^-x. It is used exactly when base is a power of ten, since only then is the
// divisor log10(base) exact; hpQ (base 50000) keeps the float64 fallback.
func negLog(base int64) apdFunc {
	p := math.Round(math.Log10(float64(base)))
	decBase, decDiv := apd.New(base, 0), apd.New(int64(p), 0)
	return apdFunc{
		toApd: func(v *apd.Decimal) (*apd.Decimal, error) {
			return pow(decBase, new(apd.Decimal).Neg(v))
		},
		fromApd: func(m *apd.Decimal) (*apd.Decimal, error) {
			l, err := log10(m)
			if err != nil {
				return nil, err
			}
			if p != 1 {
				if _, err := ctxGuard.Quo(l, l, decDiv); err != nil {
					return nil, err
				}
			}
			return l.Neg(l), nil
		},
	}
}

// apdFuncs is indexed by the UCUM <function>/@name found in mu.UnitInfo.Definition.Function. hpQ (base 50000, not a
// power of ten), tanTimes100 and 100tan are deliberately absent: hpQ's log10(base) divisor is inexact, and apd has no
// tangent, so the float64 fallback is strictly better there.
var apdFuncs = map[string]apdFunc{
	"ln": {
		toApd: func(v *apd.Decimal) (*apd.Decimal, error) {
			d := new(apd.Decimal)
			_, err := ctxGuard.Exp(d, v)
			return d, err
		},
		fromApd: func(m *apd.Decimal) (*apd.Decimal, error) {
			d := new(apd.Decimal)
			_, err := ctxGuard.Ln(d, m)
			return d, err
		},
	},
	"lg": {
		toApd:   func(v *apd.Decimal) (*apd.Decimal, error) { return pow(apdTen, v) },
		fromApd: log10,
	},
	"lgTimes2": {
		toApd: func(v *apd.Decimal) (*apd.Decimal, error) {
			h := new(apd.Decimal)
			if _, err := ctxGuard.Quo(h, v, apdTwo); err != nil {
				return nil, err
			}
			return pow(apdTen, h)
		},
		fromApd: func(m *apd.Decimal) (*apd.Decimal, error) {
			l, err := log10(m)
			if err != nil {
				return nil, err
			}
			d := new(apd.Decimal)
			_, err = ctxGuard.Mul(d, l, apdTwo)
			return d, err
		},
	},
	"ld": {
		toApd: func(v *apd.Decimal) (*apd.Decimal, error) { return pow(apdTwo, v) },
		fromApd: func(m *apd.Decimal) (*apd.Decimal, error) {
			l := new(apd.Decimal)
			if _, err := ctxGuard.Ln(l, m); err != nil {
				return nil, err
			}
			d := new(apd.Decimal)
			_, err := ctxGuard.Quo(d, l, apdLn2)
			return d, err
		},
	},

	// Negative-logarithm family: pH and homeopathic potencies
	"pH":  negLog(10),
	"hpX": negLog(10),
	"hpC": negLog(100),
	"hpM": negLog(1000),

	"sqrt": {
		toApd: func(v *apd.Decimal) (*apd.Decimal, error) {
			d := new(apd.Decimal)
			_, err := ctxGuard.Mul(d, v, v)
			return d, err
		},
		fromApd: func(m *apd.Decimal) (*apd.Decimal, error) {
			d := new(apd.Decimal)
			_, err := ctxGuard.Sqrt(d, m)
			return d, err
		},
	},
}
