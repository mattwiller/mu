# mu Wasm

A Wasm export layer over [mu](..), so a JS/TS (or any Wasm) host can convert UCUM quantities in three numeric formats:
`float64`, exact `big.Rat`, and fixed-precision `apd.Decimal`

## Build

```sh
make wasm
```

The module is a [wasip1 reactor][wasi-reactor]: the JS wrapper in `npm/index.js` calls the exported `_initialize()`
once after instantiation to build the UCUM data tables.

[wasi-reactor]: https://go.dev/blog/wasmexport#building-a-wasi-reactor

## ABI

Rational and decimal values are passed as strings, with a `mu_convert_f64` fast path using
`f64` immediates. Strings pass as `(offset, len)` pairs into a guest-owned input buffer; results come back
packed as `ptr<<32 | len` into `i64`.

### Host → guest

1. Call `mu_reserve(n: i32) -> i32` with the total byte count of all arguments. It grows the guest's input buffer
   to at least `n` bytes and returns its base pointer
2. Write the UTF-8 arguments contiguously at that base
3. Pass each argument to the export as its `(offset, len)` **relative to the base**, not as absolute pointers

**Re-read `instance.exports.memory.buffer` after any `mu_reserve` call.**
The guest's .buffer **MUST** be re-checked after any call that can grow memory
(`mu_reserve` and the entry points themselves).

### Guest → host

Results are returned as a packed `u64`: destructure it as `pointer = value >> 32n` and `length = value & 0xffffffffn`.
Then, decode from `memory.buffer` at the specified offset. The pointer addresses a guest-owned result buffer that is
**valid only until the next call**, so decode it immediately.

### Exports

```
mu_reserve(n: i32) -> i32
    Grow the input buffer to >= n bytes and return its base pointer.

mu_convert(format, mode, ov, nv, of, nf, ot, nt: i32) -> i64
    format: 0 = float64, 1 = rat, 2 = decimal
    mode:   0 = case-sensitive, 1 = case-insensitive
    (o*, n*) are (offset, len) pairs into the input buffer for value, from, to.
    Returns ptr<<32|len of the result, or 0 on error (see mu_last_error).

mu_convert_f64(mode: i32, x: f64, of, nf, ot, nt: i32) -> f64
    The float64 fast path: the value crosses as an f64 immediate and the
    result as an f64, so neither side parses or formats a decimal string.
    (of, nf) and (ot, nt) are (offset, len) pairs for from and to.
    Returns the converted value, or NaN on error (see mu_last_error).

mu_validate(mode, oc, nc: i32) -> i32
    Returns 1 when the code is a valid UCUM expression in this mode, 0 on error.

mu_commensurable(mode, oa, na, ob, nb: i32) -> i32
    Returns 2 = commensurable, 1 = not commensurable, 0 on error.

mu_last_error() -> i64
    ptr<<32|len of the message from the last failing call.
```

### Value string formats

`mu_convert` takes its input as a string, in any of three parsing modes:

- **float64** (`0`) — anything `strconv.ParseFloat` accepts; results are Go's `'g'`
  shortest-round-trip form (precision -1), which is **not** exactly the same as JS
  `Number.prototype.toString()`
- **rat** (`1`) — `big.Rat` syntax: `"3/2"`, `"1.5"`, `"1e10"`. Results are exact
  fractions: `a/b`, or `a` when the denominator is 1
- **decimal** (`2`) — anything `apd.NewFromString` accepts; results are rounded to
  34 significant digits, then reduced and rendered as plain decimal notation
  (never exponent form) — extreme magnitudes render as long strings

Malformed values and unknown units return the sentinel plus a message via
`mu_last_error`: e.g. `mu: source unit "xx": …`

## JS wrapper

```js
import { instantiate } from "mu-conv";

const mu = await instantiate("mu.wasm");  // URL, path, or bytes

mu.convert(1, "kg", "[lb_av]");             // 2.2046226218487757 (number)
mu.convertString("1", "kg", "[lb_av]");    // "2.2046226218487757"
mu.convertRational("1", "kg", "[lb_av]");        // exact fraction
mu.convertDecimal("100", "Cel", "[degF]");  // "212"
mu.convertString("1", "KG", "G", { caseInsensitive: true });
mu.validate("kg.m/s2");                     // throws on invalid
mu.commensurable("B[W]", "W");              // true
```

`convert` takes and returns a JS number; the other functions take values as
strings (numbers are coerced via `String()`) and return strings. All throw
`Error` on failure.

## Layout

- `wasm/api.go` — the platform-neutral core; all logic lives here and is
  covered by `go test` on any platform.
- `cmd/muwasm/main.go` — the `//go:wasmexport` shim: pointer arithmetic
  only, no branches worth testing. `stub.go` keeps `go build ./...` green on
  non-wasm platforms.
- `npm/index.js` — the host wrapper implementing the ABI above, published
  as the `mu-conv` package.
