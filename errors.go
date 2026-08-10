package mu

import (
	"errors"
	"strconv"
)

var (
	// ErrUnknownUnit indicates a unit expression references an atom (or prefixed atom) not defined in the UCUM tables.
	ErrUnknownUnit = errors.New("mu: unknown unit")

	// ErrIncommensurable indicates two units cannot be converted into each other because their dimensions differ.
	ErrIncommensurable = errors.New("mu: incommensurable units")

	// ErrSyntax indicates a unit expression is not well-formed UCUM.
	ErrSyntax = errors.New("mu: invalid unit expression")

	// ErrSpecialContext indicates a special (non-ratio) unit is used in a context UCUM forbids:
	// combined with other units, divided, or raised to an exponent.
	ErrSpecialContext = errors.New("mu: special unit not allowed in this context")

	// ErrRange indicates a value or result isn't representable in the value
	// type used for the conversion: non-finite input or result, a
	// coefficient too large or small for float64, or a value outside a
	// special function's domain.
	ErrRange = errors.New("mu: value outside representable range")

	// ErrComplexity indicates a unit exceeds an internal complexity budget: a
	// canonical magnitude over 2048 bits (numerator plus denominator), or a
	// composed code longer than the parser's length limit.
	ErrComplexity = errors.New("mu: expression too complex")
)

// ParseError describes a failure to parse a unit expression, recording the bad input and byte offset.
type ParseError struct {
	Code string // the unit expression that failed to parse
	Pos  int    // byte offset in Code where the problem was detected
	msg  string
	err  error // one of the sentinel errors above
}

func (e *ParseError) Error() string {
	return "mu: " + strconv.Quote(e.Code) + ": position " + strconv.Itoa(e.Pos) + ": " + e.msg
}

// Unwrap returns the underlying sentinel error (i.e. ErrSyntax, ErrUnknownUnit, ErrSpecialContext or ErrComplexity).
func (e *ParseError) Unwrap() error { return e.err }

func parseErr(code string, pos int, err error, msg string) *ParseError {
	return &ParseError{Code: code, Pos: pos, msg: msg, err: err}
}

// wrapError pairs a fully-formatted message with the sentinel it wraps, keeping errors.Is/As working without fmt.
type wrapError struct {
	msg string
	err error
}

func (e *wrapError) Error() string { return e.msg }
func (e *wrapError) Unwrap() error { return e.err }
