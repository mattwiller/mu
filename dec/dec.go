// Package dec converts UCUM quantities over github.com/shopspring/decimal values, on top of github.com/mattwiller/mu.
// mu itself doesn't depend on the decimal library; only consumers that import mu/dec compile and link it.
//
// Conversion factors derive from the root's exact rationals, rounded to Precision significant digits. Transcendental
// special functions are evaluated natively at Precision digits where decimal supports it, and fall back to the root's
// float64 closures otherwise.
package dec

import (
	"errors"

	"github.com/mattwiller/mu"
	"github.com/shopspring/decimal"
)

// Precision is the working precision (significant digits) of every decimal conversion factor and transcendental
// evaluation: 34 digits, the width of IEEE decimal128.
//
// The count is significant digits, not decimal places, so it holds at any magnitude: a result near 1E-300 carries the
// same 34 digits as one near 1, and so does one near 1E-999. What bounds it is a working range rather than a loss of
// digits inside one — dec either answers to the full precision or reports an error wrapping [mu.ErrRange], and never
// returns a silently flushed zero.
//
// There are two such bounds, because evaluating a function into a number and merely carrying one cost very different
// amounts. A transcendental result below roughly 1E-1000 is out of range: the evaluation's cost climbs
// superquadratically with depth, so past that point dec declines rather than spends minutes on an answer it would then
// have to round away. A value below roughly 1E-100000 is out of range as well, but nothing short of a deliberately
// absurd input reaches it; ordinary arithmetic and conversion factors are unaffected.
//
// The apd backend has no equivalent of the first bound — it evaluates at a significant-digit precision natively — so
// it carries transcendental results below 1E-1000 that dec refuses. The two backends agree everywhere else.
const Precision int32 = 34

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
// converter whose float64 coefficients are unrepresentable still converts decimals.
func FromConverter(c *mu.Converter) (*Converter, error) {
	if c == nil {
		return nil, errors.New("mu: nil converter")
	}
	return wrapConverter(c), nil
}
