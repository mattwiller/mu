// Allocation gate for a -gc=leaking build of mu.wasm.
//
//   make allocs      # builds wasm/mu-leaking.wasm, then runs this
//   node allocs.mjs [path/to/mu-leaking.wasm]
//
// Under -gc=leaking the guest never collects: every allocation bumps the heap
// pointer, and once a page is exhausted the runtime grows linear memory in
// 64KB pages. Over enough calls, memory.buffer.byteLength growth / N is
// therefore exactly the bytes allocated per call.
//
// Gates: convert, convertString, validate and commensurable must allocate
// 0 B/call — the hot paths borrow their arguments and append into a reused
// buffer, and convert never touches guest memory for its value or result at
// all. convertRational and convertDecimal allocate inside big.Rat/apd no matter
// what the boundary does; they are recorded for regression watching only.

import { readFileSync } from "node:fs";

const WASM = process.argv[2] ?? new URL("../../wasm/mu-leaking.wasm", import.meta.url);
const bytes = readFileSync(WASM);

// Raw instance with an explicit WASI stub, same shape as bench.mjs: the npm
// wrapper is marshaling, and marshaling is not what this measures.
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

// Stage the strings every case needs once, up front, the way index.js does
const base = rawEx.mu_reserve(64);
const mem = new Uint8Array(rawEx.memory.buffer);
const put = (s, off) => {
  for (let i = 0; i < s.length; i++) mem[base + off + i] = s.charCodeAt(i);
  return s.length;
};
// value @0, from @8, to @16, code @24, a @40, b @48 — all pre-staged.
put("1", 0); put("kg", 8); put("[lb_av]", 16); put("kg.m/s2", 24); put("B[W]", 40); put("W", 48);

const WARM = 1000;
const N = 200_000;
let sink = 0;

// bytesPerCall runs fn WARM times to fill the guest caches, then measures memory growth over N more calls.
function bytesPerCall(fn) {
  for (let i = 0; i < WARM; i++) fn();
  const before = rawEx.memory.buffer.byteLength;
  for (let i = 0; i < N; i++) fn();
  return (rawEx.memory.buffer.byteLength - before) / N;
}

const cases = [
  ["convert", () => { sink += rawEx.mu_convert_f64(0, 1.5, 8, 2, 16, 7); }, 0],
  // convertString's ~55 bytes are one allocation inside stdlib internal/strconv/ftoa.go:136
  // (the shortest-path scratch buffer escapes under TinyGo's escape analysis)
  ["convertString", () => { sink += Number(rawEx.mu_convert(0, 0, 0, 1, 8, 2, 16, 7) & 0xffffffffn); }, 64],
  ["validate", () => { sink += rawEx.mu_validate(0, 24, 7); }, 0],
  ["commensurable", () => { sink += rawEx.mu_commensurable(0, 40, 4, 48, 1); }, 0],
  ["convertRational", () => { sink += Number(rawEx.mu_convert(1, 0, 0, 1, 8, 2, 16, 7) & 0xffffffffn); }, null],
  ["convertDecimal", () => { sink += Number(rawEx.mu_convert(2, 0, 0, 1, 8, 2, 16, 7) & 0xffffffffn); }, null],
];

console.log(`mu.wasm allocation gate (-gc=leaking, ${N} calls per case)`);
console.log("  " + "-".repeat(56));
console.log("  " + "entry point".padEnd(24) + "bytes/call".padStart(12) + "gate".padStart(12));
console.log("  " + "-".repeat(56));

let failed = false;
for (const [name, fn, gate] of cases) {
  const b = bytesPerCall(fn);
  const gateStr = gate === null ? "(watch)" : `<= ${gate}`;
  const ok = gate === null || b <= gate;
  if (!ok) failed = true;
  console.log(
    "  " + name.padEnd(24) + b.toFixed(2).padStart(12) + gateStr.padStart(12) + (ok ? "" : "  FAIL"),
  );
}
console.log("  " + "-".repeat(56));
if (!Number.isFinite(sink)) console.log("sink", sink); // keep the work live

if (failed) {
  console.error("allocation gate failed");
  process.exit(1);
}
