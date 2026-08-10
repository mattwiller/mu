export interface ConvertOptions {
  /**
   * Match unit codes case-insensitively (UCUM's "case-insensitive" variant:
   * `KG`, `G`, `MO`). Defaults to false — the case-sensitive forms.
   */
  caseInsensitive?: boolean;
}

/**
 * The conversion API exported by the Wasm module.
 *
 * Values cross the Wasm boundary as strings, so the three string formats
 * share one signature; `convert` is the exception, passing its value and
 * result as numbers. Numbers passed as `value` to a string format are coerced
 * with `String()`; prefer passing strings when the literal cannot round-trip
 * through a JS number.
 */
export interface Mu {
  /**
   * Convert over float64, with the value and result as numbers — the fastest
   * path, since neither side parses or formats a decimal string. Unlike the
   * string formats, `-0` keeps its sign.
   *
   * Prefer `convertString` when you need the exact rendered digits, or
   * `convertRational`/`convertDecimal` when you need more precision than float64.
   *
   * @throws {Error} if either unit is unknown, the units are not
   * commensurable, or the value or result is not finite.
   */
  convert(
    value: number,
    from: string,
    to: string,
    options?: ConvertOptions,
  ): number;

  /**
   * Convert over float64. Results are Go's `'g'` shortest-round-trip form,
   * which is **not** `Number.prototype.toString()`: `'g'` goes exponential
   * far earlier (`1234567.891 kg → g` yields `"1.234567891e+09"`, where JS
   * would render `1234567891`).
   *
   * @throws {Error} if either unit is unknown, the units are not
   * commensurable, or the value does not parse.
   */
  convertString(
    value: string | number,
    from: string,
    to: string,
    options?: ConvertOptions,
  ): string;

  /**
   * Convert over exact rationals. Accepts `big.Rat` syntax (`"3/2"`, `"1.5"`,
   * `"1e10"`) and returns an exact fraction (`a/b`, or `a` when the
   * denominator is 1) that feeds straight back in as input.
   *
   * @throws {Error} on unknown units, incommensurable units, or a bad value.
   */
  convertRational(
    value: string | number,
    from: string,
    to: string,
    options?: ConvertOptions,
  ): string;

  /**
   * Convert over decimals at 34 significant digits. Results are plain decimal
   * notation with trailing zeros stripped, never exponent form — extreme
   * magnitudes render as long strings — and feed back in as input.
   *
   * @throws {Error} on unknown units, incommensurable units, or a bad value.
   */
  convertDecimal(
    value: string | number,
    from: string,
    to: string,
    options?: ConvertOptions,
  ): string;

  /**
   * Check that a UCUM expression is well-formed and uses known units.
   *
   * @throws {Error} describing the first problem found. Returns nothing when
   * the code is valid.
   */
  validate(code: string, options?: ConvertOptions): void;

  /**
   * Report whether two units measure the same dimension, and so can be
   * converted between.
   *
   * @throws {Error} if either code fails to parse.
   */
  commensurable(a: string, b: string, options?: ConvertOptions): boolean;
}

/** Anything `instantiate` accepts as the module's bytes or location. */
export type WasmSource = BufferSource | string | URL;

/**
 * Instantiate the bundled `mu.wasm` and cache the result. Concurrent callers
 * share one instance; a failed load is not cached and can be retried.
 */
export function load(): Promise<Mu>;

/**
 * Instantiate a module from bytes or a fetchable URL/path. Use this to control
 * caching, to stream the module yourself, or to load a build other than the
 * bundled one. `load()` is the usual entry point.
 */
export function instantiate(source: WasmSource): Promise<Mu>;

/**
 * URL of the bundled `mu.wasm`, resolved for the current host. Useful for
 * preloading the asset or wiring it into a bundler manually.
 */
export const wasmURL: URL;
