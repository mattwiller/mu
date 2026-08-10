import assert from "node:assert/strict";
import { load, wasmURL } from "../index.js";

const mu = await load();

assert.equal(mu.convertString("32", "[degF]", "Cel"), "0");
assert.equal(mu.convertRational("1", "m", "cm"), "100");
// Decimal results are reduced and always plain notation, never exponent form.
assert.equal(mu.convertDecimal("1", "m", "cm"), "100");
assert.equal(mu.convertDecimal("2", "B[W]", "W"), "100");
assert.equal(mu.convertString("1", "KG", "G", { caseInsensitive: true }), "1000");


// convert: the f64-in/f64-out fast path.
assert.equal(mu.convert(100, "CEL", "[DEGF]", { caseInsensitive: true }), 212);
assert.throws(() => mu.convert(100, "CEL", "[DEGF]"), /mu:/);
// -0 survives: no String(-0) === "0" laundering on this path.
assert.equal(Object.is(mu.convert(-0, "kg", "g"), -0), true);
assert.throws(() => mu.convert(1, "xx", "kg"), /mu:/);
assert.throws(() => mu.convert(1, "m", "s"), /mu:/);
assert.throws(() => mu.convert(Infinity, "m", "cm"), /not finite/);
assert.throws(() => mu.convert(NaN, "m", "cm"), /not finite/);

assert.equal(mu.validate("kg.m/s2"), undefined);
assert.throws(() => mu.validate("kg/"), /mu:/);

assert.equal(mu.commensurable("B[W]", "W"), true);
assert.equal(mu.commensurable("m", "s"), false);

assert.throws(() => mu.convertString("1", "xx", "kg"), /mu: .*unknown unit "xx"/);
assert.throws(() => mu.convertString("1", "m", "s"), /mu: cannot convert.*incommensurable units/);

assert.equal(await load(), mu);

const convCases = [
  // Simple ratio: y = x*a.
  { name: "kg -> [lb_av]", x: 1, from: "kg", to: "[lb_av]", want: 2.2046226218487757, tol: 1e-15 },
  { name: "[lb_av] -> kg", x: 1, from: "[lb_av]", to: "kg", want: 0.45359237, tol: 1e-15 },
  // Affine with a positive offset: y = x*9/5 + 32.
  { name: "Cel -> [degF]", x: 100, from: "Cel", to: "[degF]", want: 212, tol: 1e-15, exact: true },
  // Affine with a negative offset: y = (x - 32)*5/9 = x*5/9 - 160/9.
  { name: "[degF] -> Cel", x: 68, from: "[degF]", to: "Cel", want: 20, tol: 1e-15, exact: true },
  { name: "[degF] -> Cel", x: 32, from: "[degF]", to: "Cel", want: 0, tol: 1e-15 },
  // Affine between two special scales: 50 Cel = 40 [degRe].
  { name: "Cel -> [degRe]", x: 50, from: "Cel", to: "[degRe]", want: 40, tol: 1e-15, exact: true },
  // Transcendental specials: logarithms. pH 7 = 1e-7 mol/L, and back.
  { name: "[pH] -> mol/L", x: 7, from: "[pH]", to: "mol/L", want: 1e-7, tol: 1e-12 },
  { name: "mol/L -> [pH]", x: 1e-7, from: "mol/L", to: "[pH]", want: 7, tol: 1e-12 },
  // 20 dB = ratio 100.
  { name: "dB -> 1", x: 20, from: "dB", to: "1", want: 100, tol: 1e-12 },
];

function relDiff(got, want) {
  if (got === want) return 0;
  if (want === 0) return Math.abs(got);
  return Math.abs((got - want) / want);
}

// Rational results render as "num/den"; evaluate to a float for comparison.
function num(s) {
  const i = s.indexOf("/");
  return i < 0 ? Number(s) : Number(s.slice(0, i)) / Number(s.slice(i + 1));
}

for (const c of convCases) {
  const xs = String(c.x);
  const label = `${c.x} ${c.from} -> ${c.to}`;

  const f = mu.convert(c.x, c.from, c.to);
  assert.ok(relDiff(f, c.want) <= c.tol, `convert: ${label} = ${f}, want ${c.want}`);
  const s = Number(mu.convertString(xs, c.from, c.to));
  assert.ok(relDiff(s, c.want) <= c.tol, `convertString: ${label} = ${s}, want ${c.want}`);

  const r = num(mu.convertRational(xs, c.from, c.to));
  assert.ok(relDiff(r, c.want) <= c.tol, `convertRational: ${label} = ${r}, want ${c.want}`);
  const d = Number(mu.convertDecimal(xs, c.from, c.to));
  assert.ok(relDiff(d, c.want) <= c.tol, `convertDecimal: ${label} = ${d}, want ${c.want}`);

  if (c.exact) {
    assert.equal(r, c.want, `convertRational: ${label} = ${r}, want exactly ${c.want}`);
    assert.equal(d, c.want, `convertDecimal: ${label} = ${d}, want exactly ${c.want}`);
  }
}

console.log(`${wasmURL.pathname.split("/").pop()} ok`);
for (const c of convCases) {
  const result = mu.convertString(String(c.x), c.from, c.to);
  console.log(`${c.x} ${c.from} = ${result} ${c.to}`);
}
