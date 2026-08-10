package mu_test

import (
	"fmt"

	"github.com/mattwiller/mu"
)

// NewConverter returns a reusable [Converter] for a pair of unit codes, worth building once when converting many
// values between the same two units instead of calling [Convert] repeatedly.
func ExampleNewConverter() {
	conv, err := mu.NewConverter("kg", "[lb_av]")
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, kg := range []float64{1, 2, 10} {
		lb, _ := conv.Float64(kg)
		fmt.Printf("%.f kg = %.3f lb\n", kg, lb)
	}
	// Output:
	// 1 kg = 2.205 lb
	// 2 kg = 4.409 lb
	// 10 kg = 22.046 lb
}

// NewConverterFromUnits builds a [Converter] from already-parsed units, useful when a unit was itself built by
// [Unit.Mul], [Unit.Div] or [Unit.Pow] rather than parsed from a code.
func ExampleNewConverterFromUnits() {
	m, _ := mu.Parse("m")
	ft2, _ := mu.Parse("[ft_i]2")

	area, err := m.Mul(m) // "m2"
	if err != nil {
		fmt.Println(err)
		return
	}

	conv, err := mu.NewConverterFromUnits(area, ft2)
	if err != nil {
		fmt.Println(err)
		return
	}
	sqft, _ := conv.Float64(12)
	fmt.Printf("%.2f ft^2\n", sqft)
	// Output:
	// 129.17 ft^2
}

// Coefficients exposes the exact rational coefficients (y = a*x + b) behind a linear conversion, the extension point
// used by the companion decimal packages.
func ExampleConverter_Coefficients() {
	conv, err := mu.NewConverter("Cel", "[degF]")
	if err != nil {
		fmt.Println(err)
		return
	}
	a, b, ok := conv.Coefficients()
	if ok {
		fmt.Printf("ºF = %s(ºC) + %s", a.RatString(), b.RatString())
	}
	// Output:
	// ºF = 9/5(ºC) + 32
}

// SpecialEnds describes a conversion that passes through a transcendental special unit, where [Converter.Coefficients]
// does not apply. Here, converting bels to watts evaluates the "lg" (base-10 log) function on one side only.
func ExampleConverter_SpecialEnds() {
	conv, err := mu.NewConverter("B[W]", "W")
	if err != nil {
		fmt.Println(err)
		return
	}
	from, to, ok := conv.SpecialEnds()
	fmt.Println(from.Function, to.Function, ok)

	w, _ := conv.Float64(1) // 1 B[W] is a tenfold power increase
	fmt.Printf("%d B[W] = %.f W\n", 1, w)
	// Output:
	// lg  true
	// 1 B[W] = 10 W
}
