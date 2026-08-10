package apd

// wrapError pairs a fully-formatted message with the sentinel it wraps, keeping errors.Is/As working without fmt.
// Copied from the root's errors.go, so the message text and errors.Is(err, mu.ErrRange) behavior are identical to what
// the root's decimal path produced.
type wrapError struct {
	msg string
	err error
}

func (e *wrapError) Error() string { return e.msg }
func (e *wrapError) Unwrap() error { return e.err }
