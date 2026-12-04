//go:build wasm

// Command muwasm is the //go:wasmexport shim over github.com/mattwiller/mu/wasm. It compiles under both stock Go and
// TinyGo:
//
// tinygo build -o mu.wasm -target=wasip1 -buildmode=c-shared -no-debug ./cmd/muwasm GOOS=wasip1 GOARCH=wasm go build
// -buildmode=c-shared -o mu.wasm ./cmd/muwasm
//
// Memory model: two package-level buffers, no allocator and nothing for the host to free. The host stages its UTF-8
// arguments in `in` (see muReserve) and passes (offset, length) pairs relative to that buffer's base; results are
// copied into `out` and returned packed as ptr<<32|len. The one exception is mu_convert_f64, whose value crosses as an
// f64 immediate and whose result is an f64, so neither side touches `out` on that path.
package main

import (
	"math"
	"unsafe"

	"github.com/mattwiller/mu/wasm"
)

// in is the staging buffer for host-written arguments; out holds the most recent result. Both are retained by their
// globals, so the collector never reclaims the backing arrays and the host may address them directly.
var (
	in  = make([]byte, 1024) // full length, so arg() can slice it directly
	out = make([]byte, 0, 256)

	// lastErr is the message of the most recent failing call, read via
	// mu_last_error.
	lastErr string
)

//go:wasmexport mu_reserve
func muReserve(n uint32) uint32 {
	if uint64(n) > uint64(len(in)) {
		in = make([]byte, n)
	}
	return uint32(uintptr(unsafe.Pointer(&in[0])))
}

// mu_convert takes (offset, length) pairs into the input buffer. format: 0=float64 1=rat 2=decimal; mode:
// 0=case-sensitive 1=case-insensitive. Returns ptr<<32|len of the result, or 0 on error.
//
//go:wasmexport mu_convert
func muConvert(format, mode, ov, nv, of, nf, ot, nt uint32) uint64 {
	value, ok := arg(ov, nv)
	if !ok {
		return fail("mu: value argument outside input buffer")
	}
	from, ok := arg(of, nf)
	if !ok {
		return fail("mu: from argument outside input buffer")
	}
	to, ok := arg(ot, nt)
	if !ok {
		return fail("mu: to argument outside input buffer")
	}
	b, err := wasm.AppendConvert(out[:0], wasm.Format(format), mode != 0, value, from, to)
	if err != nil {
		return fail(err.Error())
	}
	out = b
	return pack(out)
}

// mu_convert_f64 is the float64 fast path: the value crosses as an f64 immediate and the result as an f64, so neither
// side parses or formats a decimal string. NaN is the error sentinel (see wasm.ConvertString); mu_last_error holds the
// message.
//
//go:wasmexport mu_convert_f64
func muConvertF64(mode uint32, x float64, of, nf, ot, nt uint32) float64 {
	from, ok := arg(of, nf)
	if !ok {
		fail("mu: from argument outside input buffer")
		return math.NaN()
	}
	to, ok := arg(ot, nt)
	if !ok {
		fail("mu: to argument outside input buffer")
		return math.NaN()
	}
	y, err := wasm.ConvertFloat64(mode != 0, x, from, to)
	if err != nil {
		fail(err.Error())
		return math.NaN()
	}
	return y
}

// mu_validate returns 1 when valid, 0 on error.
//
//go:wasmexport mu_validate
func muValidate(mode, oc, nc uint32) uint32 {
	code, ok := arg(oc, nc)
	if !ok {
		fail("mu: code argument outside input buffer")
		return 0
	}
	if err := wasm.Validate(mode != 0, code); err != nil {
		fail(err.Error())
		return 0
	}
	return 1
}

// mu_commensurable returns 2 = commensurable, 1 = not, 0 on error.
//
//go:wasmexport mu_commensurable
func muCommensurable(mode, oa, na, ob, nb uint32) uint32 {
	a, ok := arg(oa, na)
	if !ok {
		fail("mu: first argument outside input buffer")
		return 0
	}
	b, ok := arg(ob, nb)
	if !ok {
		fail("mu: second argument outside input buffer")
		return 0
	}
	c, err := wasm.Commensurable(mode != 0, a, b)
	if err != nil {
		fail(err.Error())
		return 0
	}
	if c {
		return 2
	}
	return 1
}

// mu_last_error returns ptr<<32|len of the message from the last failing call. The pointer is only valid until the next
// call.
//
//go:wasmexport mu_last_error
func muLastError() uint64 {
	return pack(put(lastErr))
}

// arg borrows one host-written argument as a view into the input buffer. The borrow is valid only for the duration of
// the call: the host may rewrite the buffer before the next call. Anything that retains an argument — the caches and
// the values they hold — must clone first, which the miss boundaries in case_mode.go (root, dec and apd) do. There is
// no GC hazard: borrowed strings point into `in`, a package-level global that is always reachable, so the collector
// cannot reclaim the backing array.
func arg(off, n uint32) (string, bool) {
	if uint64(off)+uint64(n) > uint64(len(in)) {
		return "", false
	}
	if n == 0 {
		return "", true // &in[off] would panic when off == len(in)
	}
	return unsafe.String(&in[off], n), true
}

// fail stashes err for mu_last_error and returns the error sentinel.
func fail(err string) uint64 {
	lastErr = err
	return 0
}

// put copies s into out and returns it. The result is valid only until the next call.
func put(s string) []byte {
	out = append(out[:0], s...)
	return out
}

// pack packs a result into ptr<<32|len. This and arg's unsafe.String are the deliberate unsafe spots: pack because the
// ABI returns a pointer, arg because borrowing beats copying — see arg's comment for the invariant.
func pack(b []byte) uint64 {
	p := uint32(uintptr(unsafe.Pointer(&in[0])))
	if len(b) > 0 {
		p = uint32(uintptr(unsafe.Pointer(&b[0])))
	}
	return uint64(p)<<32 | uint64(len(b))
}

func main() {}
