// End-to-end benchmark for mu.wasm driven from a JS host.
//
//   (cd ../wasm && tinygo build -o ../npm/mu.wasm -target=wasip1 -buildmode=c-shared \
//       -scheduler=none -no-debug ./cmd/muwasm)
//   node scripts/bench.mjs [path/to/mu.wasm]
//
// Measures the full path a real caller pays: JS string -> UTF-8 encode ->
// guest input buffer -> exported call -> decode result string. Cases mirror
// the Go benchmarks in bench_test.go so the wasm overhead can be attributed.
//
// -scheduler=none matters more than any other variable here. Without it
// TinyGo instruments every function with Asyncify for goroutine support,
// which costs 3-4 orders of magnitude per exported call (see the warning
// this prints when it detects the asyncify_* exports). muwasm has no
// goroutines, so the scheduler is dead weight.
//
// Method: each case is auto-calibrated to ~60ms per sample, sampled 12 times,
// and reported as the median (min shown too, as the least noisy estimate).
// Every result is folded into a sink so nothing is optimized away.

import { readFileSync } from "node:fs";
import { instantiate } from "../index.js";

const WASM = process.argv[2] ?? new URL("../mu.wasm", import.meta.url);
const bytes = readFileSync(WASM);

// An Asyncify-instrumented module is so much slower that reporting its
// numbers without comment would be misleading.
const asyncified = WebAssembly.Module.exports(new WebAssembly.Module(bytes))
  .some((e) => e.name.startsWith("asyncify_"));

const SAMPLES = 12;
const TARGET_NS = 60e6; // ~60ms per sample
let sink = 0;

// ---------------------------------------------------------------- harness

function measure(fn, iters) {
  const t0 = process.hrtime.bigint();
  fn(iters);
  return Number(process.hrtime.bigint() - t0);
}

// calibrate returns an iteration count whose batch runs for about TARGET_NS.
function calibrate(fn) {
  let iters = 1;
  for (; ;) {
    const ns = measure(fn, iters);
    if (ns > TARGET_NS / 8 || iters >= 1e8) {
      return Math.max(1, Math.ceil((iters * TARGET_NS) / Math.max(ns, 1)));
    }
    iters *= 4;
  }
}

const results = [];

function bench(name, fn, { unit = "op" } = {}) {
  fn(50); // warm up: JIT tiering and the guest's converter cache
  const iters = calibrate(fn);
  const samples = [];
  for (let i = 0; i < SAMPLES; i++) samples.push(measure(fn, iters) / iters);
  samples.sort((a, b) => a - b);
  const median = samples[samples.length >> 1];
  results.push({ name, median, min: samples[0], iters, unit });
  return median;
}

const fmtNs = (ns) => (ns < 1000 ? ns.toFixed(1) + " ns" : (ns / 1000).toFixed(2) + " µs");
const fmtRate = (ns) => {
  const ops = 1e9 / ns;
  return ops >= 1e6 ? (ops / 1e6).toFixed(2) + "M/s" : Math.round(ops).toLocaleString() + "/s";
};

function report(title, rows) {
  console.log(`\n${title}`);
  console.log("  " + "-".repeat(66));
  console.log("  " + "case".padEnd(34) + "median".padStart(11) + "min".padStart(11) + "rate".padStart(10));
  console.log("  " + "-".repeat(66));
  for (const r of rows) {
    const x = results.find((q) => q.name === r);
    if (!x) continue;
    console.log(
      "  " + x.name.padEnd(34) + fmtNs(x.median).padStart(11) +
      fmtNs(x.min).padStart(11) + fmtRate(x.median).padStart(10),
    );
  }
}

// ------------------------------------------------------------ one-time cost

const tInst0 = process.hrtime.bigint();
const mu = await instantiate(bytes);
const instantiateNs = Number(process.hrtime.bigint() - tInst0);

// Compile alone, to split compile from _initialize (the UCUM table build).
const tC0 = process.hrtime.bigint();
new WebAssembly.Module(bytes);
const compileNs = Number(process.hrtime.bigint() - tC0);

// --------------------------------------------------------- correctness gate
// A benchmark that measures the wrong answer measures nothing.
const expect = [
  [mu.convertString("1", "kg", "[lb_av]"), "2.2046226218487757"],
  [mu.convertString("37.5", "Cel", "[degF]"), "99.5"],
  [mu.convertString("1", "kg.m/s2", "N"), "1"],
  [mu.convertRational("1", "[in_i]", "m"), "127/5000"],
  [mu.convertDecimal("100", "Cel", "[degF]"), "212"],
  [String(mu.commensurable("B[W]", "W")), "true"],
];
for (const [got, want] of expect) {
  if (got !== want) { console.error(`bench precondition failed: got ${got}, want ${want}`); process.exit(1); }
}

// ------------------------------------------------------------------- cases

// 1. Hot float64 pair — mirrors BenchmarkConvertHot.
bench("float64 hot (kg->[lb_av])", (n) => {
  for (let i = 0; i < n; i++) sink += mu.convertString("1", "kg", "[lb_av]").length;
});

// 1b. The f64 fast path: number in, number out, no strings either way.
bench("number in/out (kg->[lb_av])", (n) => {
  for (let i = 0; i < n; i++) sink += mu.convert(1, "kg", "[lb_av]");
});

// 2. Affine/temperature — mirrors BenchmarkConvertAffine.
bench("float64 affine (Cel->[degF])", (n) => {
  for (let i = 0; i < n; i++) sink += mu.convertString("37.5", "Cel", "[degF]").length;
});

// 3. Compound expression, still a cached pair.
bench("float64 compound (kg.m/s2->N)", (n) => {
  for (let i = 0; i < n; i++) sink += mu.convertString("1", "kg.m/s2", "N").length;
});

// 4. Churn across 8 pairs — mirrors BenchmarkConvertChurn.
const pairs = [
  ["kg", "[lb_av]"], ["Cel", "[degF]"], ["m", "cm"], ["mm[Hg]", "Pa"],
  ["[in_i]", "m"], ["km/h", "m/s"], ["J", "N.m"], ["L", "mL"],
];
bench("float64 churn (8 pairs)", (n) => {
  for (let i = 0; i < n; i++) {
    const p = pairs[i & 7];
    sink += mu.convertString("1", p[0], p[1]).length;
  }
});

// 5. Varying values, fixed pair: the realistic column-of-data shape, where
// the value string differs every call but the converter stays hot.
bench("float64 varying values", (n) => {
  for (let i = 0; i < n; i++) sink += mu.convertString(i * 0.5, "kg", "[lb_av]").length;
});

// 6-7. The other two numeric backends.
bench("rat exact (kg->[lb_av])", (n) => {
  for (let i = 0; i < n; i++) sink += mu.convertRational("1", "kg", "[lb_av]").length;
});
bench("decimal 34-digit (Cel->[degF])", (n) => {
  for (let i = 0; i < n; i++) sink += mu.convertDecimal("100", "Cel", "[degF]").length;
});

// 8-9. Non-conversion entry points.
bench("validate (kg.m/s2)", (n) => {
  for (let i = 0; i < n; i++) { mu.validate("kg.m/s2"); sink++; }
});
bench("commensurable (B[W] vs W)", (n) => {
  for (let i = 0; i < n; i++) sink += mu.commensurable("B[W]", "W") ? 1 : 0;
});

// 10. Error path: sentinel + mu_last_error + JS Error construction.
bench("error path (unknown unit)", (n) => {
  for (let i = 0; i < n; i++) {
    try { mu.convertString("1", "xx", "kg"); } catch (e) { sink += e.message.length; }
  }
});

// 11. Large value: shows sensitivity to string length, not unit complexity.
const big = "1" + "0".repeat(1500);
bench("rat 1501-digit value", (n) => {
  for (let i = 0; i < n; i++) sink += mu.convertRational(big, "kg", "g").length;
});

// ------------------------------------------------- boundary cost decomposition
// A second, raw instance so the floor can be measured without the wrapper.
const dec = new TextDecoder();
let rawEx = null;
const rawExplicit = {
  random_get: (p, l) => { globalThis.crypto.getRandomValues(new Uint8Array(rawEx.memory.buffer, p, l)); return 0; },
  clock_time_get: (id, prec, out) => {
    new DataView(rawEx.memory.buffer).setBigUint64(out, BigInt(Date.now()) * 1000000n, true); return 0;
  },
  args_sizes_get: (a, b) => { const v = new DataView(rawEx.memory.buffer); v.setUint32(a, 0, true); v.setUint32(b, 0, true); return 0; },
  environ_sizes_get: (a, b) => { const v = new DataView(rawEx.memory.buffer); v.setUint32(a, 0, true); v.setUint32(b, 0, true); return 0; },
  fd_prestat_get: () => 8,
  fd_prestat_dir_name: () => 8,
};
const wasi = {};
for (const imp of WebAssembly.Module.imports(new WebAssembly.Module(bytes))) {
  if (imp.module !== "wasi_snapshot_preview1" || imp.kind !== "function") continue;
  wasi[imp.name] = rawExplicit[imp.name] ?? (() => 0);
}
rawEx = (await WebAssembly.instantiate(bytes, { wasi_snapshot_preview1: wasi })).instance.exports;
rawEx._initialize();

// Bare exported call, no strings at all: the JS->wasm call floor.
bench("floor: mu_reserve only", (n) => {
  for (let i = 0; i < n; i++) sink += rawEx.mu_reserve(8);
});

// Stage three args the way index.js actually does it: a charCodeAt loop per
// string into a buffer already large enough, so no mu_reserve call. An earlier
// version of this floor used TextEncoder.encode(), which costs ~9x as much and
// is not on the wrapper's path — it put the blame on marshaling instead of the
// guest.
const rawBase = rawEx.mu_reserve(64);
const rawMem = new Uint8Array(rawEx.memory.buffer);
const rawPut = (s, off) => {
  for (let i = 0; i < s.length; i++) rawMem[rawBase + off + i] = s.charCodeAt(i);
  return s.length;
};
bench("floor: stage 3 args", (n) => {
  for (let i = 0; i < n; i++) {
    let off = 0;
    off += rawPut("1", off);
    off += rawPut("kg", off);
    off += rawPut("[lb_av]", off);
    sink += off;
  }
});

// The guest call alone, arguments already in place: no encoding, no decoding.
// This is the floor that dominates, and the one to attack first.
rawPut("1", 0); rawPut("kg", 1); rawPut("[lb_av]", 3);
bench("floor: guest mu_convert only", (n) => {
  for (let i = 0; i < n; i++) sink += rawEx.mu_convert(0, 0, 0, 1, 1, 2, 3, 7) === 0n ? 1 : 0;
});

// The f64 fast path's floor: same staged units, but the value crosses as an
// f64 immediate and the result as an f64 — no ParseFloat, no AppendFloat.
bench("floor: guest mu_convert_f64", (n) => {
  for (let i = 0; i < n; i++) sink += rawEx.mu_convert_f64(0, 1, 1, 2, 3, 7);
});

// Splitting the i64 return into (ptr, len) costs two BigInt operations.
const rawPacked = rawEx.mu_convert(0, 0, 0, 1, 1, 2, 3, 7);
bench("floor: unpack i64 result", (n) => {
  for (let i = 0; i < n; i++) sink += Number(rawPacked >> 32n) + Number(rawPacked & 0xffffffffn);
});

// Decode a result string of typical length (18 bytes for this pair).
bench("floor: decode result string", (n) => {
  const view = new Uint8Array(rawEx.memory.buffer, Number(rawPacked >> 32n), Number(rawPacked & 0xffffffffn));
  for (let i = 0; i < n; i++) sink += dec.decode(view).length;
});

// Native JS reference point: the arithmetic the conversion actually performs.
const F = 2.2046226218487757;
bench("reference: native JS multiply", (n) => {
  for (let i = 0; i < n; i++) sink += (i * F) > 0 ? 1 : 0;
});

// --------------------------------------------------------------- throughput
// The number an integrator cares about: a column of 100k values, one hot pair.
const N = 100_000;
const column = Array.from({ length: N }, (_, i) => String(i * 0.25));
const tT0 = process.hrtime.bigint();
let acc = 0;
for (let i = 0; i < N; i++) acc += mu.convertString(column[i], "kg", "[lb_av]").length;
const throughputNs = Number(process.hrtime.bigint() - tT0);
sink += acc;

// ------------------------------------------------------------------ output

console.log(`mu.wasm end-to-end benchmark`);
console.log(`  module    ${String(WASM).replace(/^.*\//, "")}  (${(bytes.length / 1024).toFixed(0)} KB)`);
console.log(`  node      ${process.version}  on  ${process.platform}/${process.arch}`);
console.log(`  method    median of ${SAMPLES} samples, ~${(TARGET_NS / 1e6).toFixed(0)}ms each, auto-calibrated`);
if (asyncified) {
  console.log(`\n  !! This module carries Asyncify instrumentation (asyncify_* exports).`);
  console.log(`     Every exported call pays 3-4 orders of magnitude for a scheduler`);
  console.log(`     muwasm never uses. Rebuild with -scheduler=none.`);
}

console.log(`\nOne-time startup`);
console.log("  " + "-".repeat(66));
console.log("  " + "compile module".padEnd(34) + fmtNs(compileNs).padStart(11));
console.log("  " + "instantiate + _initialize".padEnd(34) + fmtNs(instantiateNs).padStart(11));

report("Conversions (end-to-end: encode -> call -> decode)", [
  "number in/out (kg->[lb_av])",
  "float64 hot (kg->[lb_av])",
  "float64 affine (Cel->[degF])",
  "float64 compound (kg.m/s2->N)",
  "float64 churn (8 pairs)",
  "float64 varying values",
  "rat exact (kg->[lb_av])",
  "decimal 34-digit (Cel->[degF])",
  "rat 1501-digit value",
]);

report("Other entry points", [
  "validate (kg.m/s2)",
  "commensurable (B[W] vs W)",
  "error path (unknown unit)",
]);

report("Where the time goes", [
  "floor: mu_reserve only",
  "floor: stage 3 args",
  "floor: guest mu_convert only",
  "floor: guest mu_convert_f64",
  "floor: unpack i64 result",
  "floor: decode result string",
  "reference: native JS multiply",
]);

const pick = (name) => results.find((r) => r.name === name).median;
const hot = pick("float64 hot (kg->[lb_av])");
const guest = pick("floor: guest mu_convert only");
const stage = pick("floor: stage 3 args");
const unpack = pick("floor: unpack i64 result");
const decode = pick("floor: decode result string");

console.log(`\nThroughput`);
console.log("  " + "-".repeat(66));
console.log(`  100,000 conversions, one hot pair   ${(throughputNs / 1e6).toFixed(1)} ms  ` +
  `(${fmtRate(throughputNs / N)}, ${fmtNs(throughputNs / N)}/conv)`);

console.log(`\nAttribution (hot float64 = ${fmtNs(hot)})`);
console.log("  " + "-".repeat(66));
if (hot > guest + stage + unpack + decode) {
  const row = (label, ns) => console.log(
    "  " + label.padEnd(36) + fmtNs(ns).padStart(10) +
    `${((100 * ns) / hot).toFixed(0)}%`.padStart(7));
  row("guest mu_convert", guest);
  row("stage 3 args into guest memory", stage);
  row("unpack i64 + decode result", unpack + decode);
  row("wrapper dispatch (remainder)", hot - guest - stage - unpack - decode);
} else {
  // Happens on Asyncify builds: the per-call tax swamps the floors this is
  // meant to separate, so the subtraction is meaningless.
  console.log(`  (skipped: the floors do not sum to less than the whole call,`);
  console.log(`   so the breakdown would be nonsense — see the warning above)`);
}
// The comparable native number is wasm.Convert: string in, string out, the
// same work the guest does. mu.Convert's 8.3 ns (bench_test.go) takes and
// returns float64, skipping the ParseFloat/FormatFloat the boundary requires.
console.log("  " + "-".repeat(66));
console.log(`  native Go, same work (wasm/api_test.go)  49 ns  ` +
  `(guest overhead: ${(guest / 49.4).toFixed(1)}x)`);

if (!Number.isFinite(sink)) console.log("sink", sink); // keep the work live
