// Package wasm is the platform-neutral core of mu's wasm export layer: it converts UCUM quantities whose values cross
// the boundary as strings, in one of three numeric formats, plus a float64 fast path (ConvertFloat64) where both value
// and result cross as numbers. This keeps the //go:wasmexport shim in cmd/muwasm down to pointer arithmetic, and this
// package testable with plain `go test`.
package wasm

import (
	"errors"
	"math/big"
	"strconv"
	"unsafe"

	"github.com/cockroachdb/apd/v3"
	"github.com/mattwiller/mu"
	dec "github.com/mattwiller/mu/apd"
)

// Format selects the numeric backend a conversion runs on. The values match the format codes of the wasm ABI
// (cmd/muwasm).
type Format uint32

const (
	Float64 Format = iota // strconv.ParseFloat / strconv.FormatFloat
	Rat                   // math/big.Rat, exact
	Decimal               // apd.Decimal at dec.Precision
)

// Convert converts value from one unit to another in the given format and case mode. Value and result are strings in
// every format.
func Convert(f Format, ci bool, value, from, to string) (string, error) {
	b, err := AppendConvert(nil, f, ci, value, from, to)
	if len(b) == 0 {
		return "", err
	}
	return unsafe.String(&b[0], len(b)), err // b created by AppendConvert, cannot escape
}

// AppendConvert is Convert with the result appended to dst instead of allocated fresh, so a caller with a reusable
// buffer pays no allocation on a cache hit. The appended bytes are exactly what Convert would return.
func AppendConvert(dst []byte, f Format, ci bool, value, from, to string) ([]byte, error) {
	switch f {
	case Float64:
		x, err := strconv.ParseFloat(value, 64)
		if err != nil {
			return dst, errors.New("mu: value " + strconv.Quote(value) + ": " + err.Error())
		}
		y, err := rootMode(ci).Convert(x, from, to)
		if err != nil {
			return dst, err
		}
		return strconv.AppendFloat(dst, y, 'g', -1, 64), nil
	case Rat:
		x, ok := new(big.Rat).SetString(value)
		if !ok {
			return dst, errors.New("mu: value " + strconv.Quote(value) + ": not a rational number")
		}
		z, err := rootMode(ci).ConvertRat(new(big.Rat), x, from, to)
		if err != nil {
			return dst, err
		}
		return appendRat(dst, z), nil
	case Decimal:
		d, cond, err := apd.NewFromString(value)
		if err != nil || cond.Any() {
			var msg string
			if err != nil {
				msg = err.Error()
			} else {
				msg = cond.String()
			}
			return dst, errors.New("mu: value " + strconv.Quote(value) + ": " + msg)
		}
		r, err := decMode(ci).Convert(d, from, to)
		if err != nil {
			return dst, err
		}
		// apd.String renders per the GDA spec: it keeps the scale the
		// arithmetic produced ("212.0", "100.000...0" out of a 34-digit
		// special) and switches to exponent form once the exponent grows.
		// Neither travels well across the boundary, where the result is a
		// display string. Reduce drops the trailing zeros and Append('f')
		// forces plain notation, so extreme magnitudes render long rather
		// than scientific.
		r.Reduce(r)
		return r.Append(dst, 'f'), nil
	default:
		return dst, errors.New("mu: unknown format " + strconv.Itoa(int(f)))
	}
}

// appendRat renders z exactly as RatString does: the bare numerator when the denominator is 1, "num/den" otherwise.
func appendRat(dst []byte, z *big.Rat) []byte {
	dst = z.Num().Append(dst, 10)
	if !z.IsInt() {
		dst = append(dst, '/')
		dst = z.Denom().Append(dst, 10)
	}
	return dst
}

// ConvertFloat64 converts x over float64 with the value and result as numbers, skipping the ParseFloat/FormatFloat the
// string boundary requires.
//
// A successful conversion is always finite, so callers may use NaN as an unambiguous error sentinel — which the wasm
// ABI does.
func ConvertFloat64(ci bool, x float64, from, to string) (float64, error) {
	return rootMode(ci).Convert(x, from, to)
}

// Validate reports whether code is a valid UCUM expression in this mode.
func Validate(ci bool, code string) error {
	return rootMode(ci).Validate(code)
}

// Commensurable reports whether values in a convert to b.
func Commensurable(ci bool, a, b string) (bool, error) {
	return rootMode(ci).Commensurable(a, b)
}

func rootMode(ci bool) mu.CaseMode {
	if ci {
		return mu.CaseInsensitive
	}
	return mu.CaseSensitive
}

func decMode(ci bool) dec.CaseMode {
	if ci {
		return dec.CaseInsensitive
	}
	return dec.CaseSensitive
}
