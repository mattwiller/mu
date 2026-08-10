package mu_test

import (
	"fmt"

	"github.com/mattwiller/mu"
)

// Canonical reduces a [Unit] to an exact magnitude over the seven UCUM base units. The rendered form carries no
// magnitude and always parses back to the same canonical form, so it works as an equivalence key for indexing or
// comparison.
func ExampleUnit_Canonical() {
	u, _ := mu.Parse("mm[Hg].min/L")
	c := u.Canonical()

	fmt.Println(c.String())
	fmt.Println(c.Magnitude().RatString())
	fmt.Println(c.Float64())
	fmt.Println(c.Dimension().Exp(mu.Length), c.Dimension().Exp(mu.Time), c.Dimension().Exp(mu.Mass))

	p, _ := mu.Parse("Pa.s/m3")
	fmt.Println(c.Commensurable(p.Canonical())) // same dimension
	fmt.Println(c.Equal(p.Canonical()))         // different magnitude
	// Output:
	// g/m4/s
	// 7999320000
	// 7.99932e+09
	// -4 -1 1
	// true
	// false
}

// Expanded reduces a [Unit] to the base units, like [Unit.Canonical], but keeps the magnitude in the rendered
// expression, so the result parses back to a unit that converts 1:1 with the original.
func ExampleUnit_Expanded() {
	u, _ := mu.Parse("kg")
	fmt.Println(u.Expanded())
	// Output:
	// 1000.g
}

// IsSpecial and IsArbitrary flag units [Unit.Mul], [Unit.Div] and [Unit.Pow] refuse to combine: special units are
// defined by a function rather than a ratio, and arbitrary units are commensurable only with themselves.
func ExampleUnit_IsSpecial() {
	cel, _ := mu.Parse("Cel")
	kg, _ := mu.Parse("kg")
	iu, _ := mu.Parse("[IU]")

	fmt.Println(cel.IsSpecial(), kg.IsSpecial())
	fmt.Println(iu.IsArbitrary(), kg.IsArbitrary())
	// Output:
	// true false
	// true false
}
