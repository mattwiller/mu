package govalues

import "github.com/govalues/decimal"

// govaluesFunc is the decimal-native function pair for one UCUM special function. A name with no entry falls back
// through the root's float64 closures. Functions are responsible for their own domain and underflow checks.
type govaluesFunc struct {
	toDec   func(v decimal.Decimal) (decimal.Decimal, error)
	fromDec func(m decimal.Decimal) (decimal.Decimal, error)
}

// govaluesFuncs contains sqrt only: v0.1.29, the latest Go 1.21-compatible release, provides no Exp, Log, Log2, Log10,
// or decimal-exponent Pow. hpQ and the tangent functions keep the float64 fallback on every release.
var govaluesFuncs = map[string]govaluesFunc{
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
