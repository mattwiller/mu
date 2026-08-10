// Package mu implements UCUM (Unified Code for Units of Measure): it embeds the UCUM v2.2 tables, parses unit
// expressions, and converts values between commensurable units over float64 and math/big.Rat.
// For fixed-precision decimal values, see the companion packages
// [github.com/mattwiller/mu/dec] and [github.com/mattwiller/mu/apd].
//
// [Convert] is the typical entry point. Magnitudes are computed exactly with `big.Rat`; transcendental
// special functions (logarithmic levels, pH, square root, tangent) are evaluated in `float64`
// Converters are cached, so repeated calls for the same units are cheap.
//
// UCUM has two incompatible code variants, case-sensitive and case-insensitive. The package-level
// functions parse case-sensitively; [CaseInsensitive] exposes the other (see [CaseMode]).
//
// A parsed [Unit] can be composed with others via Mul/Div/Pow, and the UCUM data tables themselves are readable
// through [LookupUnit], [LookupPrefix], [Units] and [Prefixes].
package mu

import (
	"math/big"
)

// Convert converts x from one unit to another, parsed case-sensitively (see [CaseInsensitive]).
// It returns an error wrapping [ErrRange] when x or the result is not finite.
func Convert(x float64, from string, to string) (float64, error) {
	return CaseSensitive.Convert(x, from, to)
}

// ConvertRat converts x from unit from to unit to, writing the result into z (the math/big destination-argument
// convention). Units are parsed case-sensitively.
func ConvertRat(z, x *big.Rat, from string, to string) (*big.Rat, error) {
	return CaseSensitive.ConvertRat(z, x, from, to)
}

// NewConverter returns the shared, immutable converter for the (from, to) pair, parsed case-sensitively.
func NewConverter(from, to string) (*Converter, error) {
	return CaseSensitive.NewConverter(from, to)
}

// NewConverterFromUnits builds a converter between two already-parsed units, which may come from either
// case-sensitivity mode.
func NewConverterFromUnits(from, to *Unit) (*Converter, error) {
	return newConverter(from, to)
}

// Parse parses a UCUM unit expression case-sensitively (see [CaseInsensitive]).
func Parse(code string) (*Unit, error) {
	return CaseSensitive.Parse(code)
}

// Validate reports whether code is a valid case-sensitive UCUM unit expression (see [CaseMode.Validate]).
func Validate(code string) error {
	return CaseSensitive.Validate(code)
}

// Commensurable reports whether values in unit a can be converted to unit b, parsed case-sensitively; see
// [CaseMode.Commensurable].
func Commensurable(a, b string) (bool, error) {
	return CaseSensitive.Commensurable(a, b)
}
