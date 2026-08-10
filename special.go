package mu

import (
	"math"
	"math/big"
)

// specialFunc is a UCUM special function, and is the special-function identity of a non-ratio unit: the defining
// magnitude and dimension (gamma) live in the atom's canonical form.
type specialFunc struct {
	name string   // the UCUM <function>/@name, e.g. "lg"
	beta *big.Rat // used for affine offset

	// functions for transcendental cases
	toF64   func(x float64) float64
	fromF64 func(m float64) float64
}

// negLog builds a member of the "negative logarithm to a fixed base" family, x = -log_base(m) --> m = base^-x.
// UCUM uses it for pH and for the homeopathic potency scales, which differ from pH and from each other only in base.
func negLog(name string, base int64) *specialFunc {
	fb := float64(base)
	div := math.Log10(fb)
	return &specialFunc{
		name:    name,
		toF64:   func(x float64) float64 { return math.Pow(fb, -x) },
		fromF64: func(m float64) float64 { return -math.Log10(m) / div },
	}
}

// specialFuncs is indexed by the <function>/@name attribute found in ucum-essence.xml
var specialFuncs = map[string]*specialFunc{
	// Affine temperature scales: x unit = (x + beta) * gamma
	"Cel":   {name: "Cel", beta: big.NewRat(5463, 20)},    // 273.15
	"degF":  {name: "degF", beta: big.NewRat(45967, 100)}, // 459.67
	"degRe": {name: "degRe", beta: big.NewRat(5463, 25)},  // 218.52

	"ln": {
		name:    "ln",
		toF64:   math.Exp,
		fromF64: math.Log,
	},
	"lg": {
		name:    "lg",
		toF64:   func(x float64) float64 { return math.Pow(10, x) },
		fromF64: math.Log10,
	},
	"lgTimes2": {
		name:    "lgTimes2",
		toF64:   func(x float64) float64 { return math.Pow(10, x/2) },
		fromF64: func(m float64) float64 { return 2 * math.Log10(m) },
	},
	"ld": {
		name:    "ld",
		toF64:   func(x float64) float64 { return math.Pow(2, x) },
		fromF64: math.Log2,
	},

	// Negative-logarithm family: pH and homeopathic potencies
	"pH":  negLog("pH", 10),
	"hpX": negLog("hpX", 10),
	"hpC": negLog("hpC", 100),
	"hpM": negLog("hpM", 1000),
	"hpQ": negLog("hpQ", 50000),

	"tanTimes100": {
		name:    "tanTimes100",
		toF64:   func(x float64) float64 { return math.Atan(x / 100) },
		fromF64: func(m float64) float64 { return 100 * math.Tan(m) },
	},
	"100tan": {
		name: "100tan",
		// gamma is deg, so the function works in degrees: x = 100*tan(m) for m in degrees
		toF64:   func(x float64) float64 { return math.Atan(x/100) * 180 / math.Pi },
		fromF64: func(m float64) float64 { return 100 * math.Tan(m*math.Pi/180) },
	},
	"sqrt": {
		name:    "sqrt",
		toF64:   func(x float64) float64 { return x * x },
		fromF64: math.Sqrt,
	},
}
