package mu_test

import (
	"errors"
	"fmt"
	"math/big"

	"github.com/mattwiller/mu"
)

// Convert is the entry point for one-off conversions of a float64 quantity between two commensurable UCUM units.
func ExampleConvert() {
	kg, err := mu.Convert(1, "kg", "[lb_av]")
	fmt.Println(kg, err)

	f, err := mu.Convert(100, "Cel", "[degF]")
	fmt.Println(f, err)

	_, err = mu.Convert(100, "kg", "nm")
	fmt.Println(err)
	// Output:
	// 2.2046226218487757 <nil>
	// 212 <nil>
	// mu: cannot convert kg to nm: mu: incommensurable units
}

// ConvertRat is the exact-arithmetic counterpart of [Convert]: it follows the math/big destination-argument
// convention, writing the result into z and returning it.
func ExampleConvertRat() {
	lb, err := mu.ConvertRat(new(big.Rat), big.NewRat(1, 1), "kg", "[lb_av]")
	fmt.Println(lb.RatString(), err)
	// Output:
	// 100000000/45359237 <nil>
}

// Parse checks a UCUM unit expression and returns the parsed [Unit], which can then be inspected, converted, or
// combined algebraically. A malformed expression reports the byte offset where parsing failed.
func ExampleParse() {
	u, err := mu.Parse("kg.m/s2")
	fmt.Println(u, err)

	_, err = mu.Parse("kg.m/s^2")
	var perr *mu.ParseError
	if errors.As(err, &perr) {
		fmt.Printf("parse error at char %d: %s\n", perr.Pos, perr.Unwrap().Error())
	}
	// Output:
	// kg.m/s2 <nil>
	// parse error at char 5: mu: unknown unit
}

// Validate reports whether a UCUM unit expression is well-formed, without needing the parsed [Unit].
func ExampleValidate() {
	fmt.Println(mu.Validate("mm[Hg]"))
	fmt.Println(mu.Validate("mm[hg]"))
	// Output:
	// <nil>
	// mu: "mm[hg]": position 0: unknown unit "mm[hg]"
}

// Commensurable reports whether two unit expressions describe the same kind of quantity, so that a value in one can
// be converted to the other.
func ExampleCommensurable() {
	ok, err := mu.Commensurable("B[W]", "W")
	fmt.Println(ok, err)

	ok, err = mu.Commensurable("B[W]", "V")
	fmt.Println(ok, err)
	// Output:
	// true <nil>
	// false <nil>
}
