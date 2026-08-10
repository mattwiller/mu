package mu_test

import (
	"fmt"

	"github.com/mattwiller/mu"
)

// Mul, Div and Pow compose parsed units algebraically, cancelling factors where possible.
func ExampleUnit_Mul() {
	m, _ := mu.Parse("m")
	s, _ := mu.Parse("s")

	area, err := m.Mul(m)
	fmt.Printf("area: %s %v\n", area, err)

	speed, err := m.Div(s)
	fmt.Printf("speed: %s %v\n", speed, err)

	back, err := speed.Mul(s) // composition cancels back to meters
	fmt.Printf("canceled: %s %v\n", back, err)

	vol, err := m.Pow(3)
	fmt.Printf("volume: %s %v\n", vol, err)

	invS, err := s.Pow(-1)
	fmt.Printf("inverse: %s %v\n", invS, err)

	dimensionless, err := speed.Pow(0)
	fmt.Printf("dimensionless: %s %v\n", dimensionless, err)

	// Special units (Cel, B[W], [pH], ...) can't take part in unit algebra.
	cel, _ := mu.Parse("Cel")
	_, err = cel.Mul(m)
	fmt.Println(err)
	// Output:
	// area: m2 <nil>
	// speed: m/s <nil>
	// canceled: m <nil>
	// volume: m3 <nil>
	// inverse: 1/s <nil>
	// dimensionless: 1 <nil>
	// mu: special unit not allowed in this context: left operand "Cel" is a special unit
}

// FromCanonical builds a [Unit] back out of a [Canonical] form, so a value computed or stored as canonical magnitude
// and dimension can be fed into a [Converter] again.
func ExampleFromCanonical() {
	kg, _ := mu.Parse("kg")
	u, err := mu.FromCanonical(kg.Canonical())
	fmt.Println(u, err)

	conv, _ := mu.NewConverterFromUnits(kg, u)
	x, _ := conv.Float64(1)
	fmt.Println(x) // kg and its own canonical form convert 1:1
	// Output:
	// 1000.g <nil>
	// 1
}
