// Package apd converts UCUM quantities over github.com/cockroachdb/apd/v3 values, on top of github.com/mattwiller/mu.
// mu itself doesn't depend on the decimal library; only consumers that import mu/apd compile and link it.
//
// Conversion factors derive from the root's exact rationals, rounded to Precision significant digits. Transcendental
// special functions are evaluated natively at Precision digits where apd supports it, and fall back to the root's
// float64 closures otherwise.
package apd

import (
	"errors"

	"github.com/cockroachdb/apd/v3"
	"github.com/mattwiller/mu"
)

// Precision is the working precision (significant digits) of every decimal conversion factor and transcendental
// evaluation: 34 digits, the width of IEEE decimal128.
//
// Values themselves range as far as apd.MinExponent and apd.MaxExponent, which is where this backend differs from
// mu/dec: apd evaluates a transcendental function at a significant-digit precision natively, so it carries results
// below 1E-1000 that dec reports as [mu.ErrRange]. The two agree at every magnitude either of them will answer for.
const Precision uint32 = 34

// Convert converts d from one unit to another, parsing both units case-sensitively (see CaseInsensitive for the other
// UCUM variant).
func Convert(d *apd.Decimal, from, to string) (*apd.Decimal, error) {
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
// converter whose float64 coefficients are unrepresentable still converts decimals.
func FromConverter(c *mu.Converter) (*Converter, error) {
	if c == nil {
		return nil, errors.New("mu: nil converter")
	}
	return wrapConverter(c), nil
}
