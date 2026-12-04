// Package govalues converts UCUM quantities over github.com/govalues/decimal values, on top of
// github.com/mattwiller/mu. mu itself doesn't depend on the decimal library; only consumers that import mu/govalues
// compile and link it.
//
// Conversion factors derive from the root's exact rationals, rounded to at most Precision significant digits. Unlike
// mu/dec and mu/apd, this backend uses a fixed-width decimal: values have at most 19 digits, a scale of at most 19
// decimal places, and an absolute value no greater than 9,999,999,999,999,999,999. Near the lower magnitude limit the
// fixed scale leaves fewer than 19 significant digits. Arithmetic rounds half to even. Values or results outside that
// range, including nonzero results that would round to zero, return an error wrapping mu.ErrRange.
//
// Square roots, exponentials, logarithms, and powers of 2, 10, 100, and 1000 are evaluated natively. When a native
// evaluation leaves the range above, such as the canonical 1E20 W of 20 B[W] in TW, the conversion is retried through
// the root's float64 closures with exact intermediates, so only the input and the result must fit. The tangent
// functions and homeopathic potency hpQ always use the float64 closures.
package govalues

import (
	"errors"

	"github.com/govalues/decimal"
	"github.com/mattwiller/mu"
)

// Precision is the maximum number of significant digits carried by decimal.Decimal arithmetic. Values near the lower
// magnitude limit carry fewer digits because decimal.Decimal has a fixed maximum scale.
const Precision = decimal.MaxPrec

// Convert converts d from one unit to another, parsing both units case-sensitively (see CaseInsensitive for the other
// UCUM variant).
func Convert(d decimal.Decimal, from, to string) (decimal.Decimal, error) {
	return CaseSensitive.Convert(d, from, to)
}

// NewConverter returns the shared, immutable decimal converter for the (from, to) pair, parsed case-sensitively. The
// one-shot Convert hits the same cache, so hoisting this is for convenience, not performance.
func NewConverter(from, to string) (*Converter, error) {
	return CaseSensitive.NewConverter(from, to)
}

// NewConverterFromUnits builds a decimal converter between two already-parsed units. The units may come from either
// case-sensitivity mode: canonical forms are mode-independent.
func NewConverterFromUnits(from, to *mu.Unit) (*Converter, error) {
	c, err := mu.NewConverterFromUnits(from, to)
	if err != nil {
		return nil, err
	}
	return FromConverter(c)
}

// FromConverter wraps an existing root converter. Its decimal coefficients derive from the exact rational core, so a
// converter whose float64 coefficients are unrepresentable may still convert decimals within this backend's range.
func FromConverter(c *mu.Converter) (*Converter, error) {
	if c == nil {
		return nil, errors.New("mu: nil converter")
	}
	return wrapConverter(c), nil
}
