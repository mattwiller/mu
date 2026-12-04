package govalues

import (
	"errors"

	"github.com/mattwiller/mu"
)

// wrapError pairs a fully-formatted message with the sentinel it wraps, keeping errors.Is/As working without fmt.
type wrapError struct {
	msg string
	err error
}

func (e *wrapError) Error() string { return e.msg }
func (e *wrapError) Unwrap() error { return e.err }

var errUnderflow = errors.New("nonzero result rounded to zero")

func rangeError(err error) error {
	return &wrapError{"mu: value outside representable range: " + err.Error(), mu.ErrRange}
}
