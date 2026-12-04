// Package e2e holds the end-to-end tests that drive every numeric backend (float64, big.Rat, mu/dec, mu/apd,
// mu/govalues) over shared cases. It lives in its own module so that no published module depends on multiple decimal
// libraries; it has no API.
package e2e
