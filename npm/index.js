// mu-conv: UCUM unit conversion, backed by mu.wasm.
//
//   import { load } from "mu-conv";
//   const mu = await load();
//   mu.convert(1, "kg", "[lb_av]");         // 2.2046226218487757
//   mu.convertString("1", "kg", "[lb_av]");  // "2.2046226218487757"
//
// `load` resolves the bundled mu.wasm for the current host (node: read from
// disk, browser/bundler: fetch the asset URL) and instantiates it once. Use
// `instantiate` when you want to supply the bytes yourself.
//
// Values cross the boundary as strings, so the three numeric formats share
// one signature; `convert` is the exception, passing its value and result as
// f64 immediates. Conversion errors throw Error with the library's message.

import { wasmSource, wasmURL } from "#wasm-source";

export { wasmURL };

const enc = new TextEncoder(), dec = new TextDecoder();

let pending = null;

// Instantiate the bundled module, memoizing the result. A failed load is not
// cached, so a transient fetch error can be retried.
export function load() {
  if (!pending) {
    pending = (async () => {
      try {
        return await instantiate(await wasmSource());
      } catch (err) {
        pending = null;
        throw err;
      }
    })();
  }
  return pending;
}

export async function instantiate(source) {
  const module = await compile(source);
  const host = { memory: null };
  const { exports: ex } = await WebAssembly.instantiate(module, wasiImports(host));
  host.memory = ex.memory;
  // A c-shared wasip1 module is a reactor: package init (the UCUM table build) runs in _initialize
  if (typeof ex._initialize === "function") ex._initialize();
  return makeApi(ex);
}

// Compile the module exactly once, then instantiate that Module. Instantiating
// from raw bytes instead would compile the same 300 KB a second time, on top of
// the sync compile the old import-enumeration pass already needed. Given a URL,
// compiling as the bytes stream in means nothing waits on the full download.
async function compile(source) {
  if (source instanceof ArrayBuffer || ArrayBuffer.isView(source)) {
    return WebAssembly.compile(source);
  }
  if (typeof WebAssembly.compileStreaming === "function") {
    try {
      return await WebAssembly.compileStreaming(fetch(source));
    } catch {
      // Streaming compile rejects when the server does not send
      // application/wasm; buffer the bytes instead.
    }
  }
  return WebAssembly.compile(await (await fetch(source)).arrayBuffer());
}

// wasip1 modules import from wasi_snapshot_preview1; the guest only ever
// touches most of these on exit/panic paths, so inert stubs suffice. The
// Proxy answers every name we don't implement with a no-op, so a toolchain
// version that imports something new still instantiates.
//
// The handlers that do work are all needed before or during _initialize:
// random_get seeds the cache hash (internal/hash), and a stock-Go build
// (`make wasm-go`) panics with "nanotime returning zero" or hangs scanning
// preopens unless clock_time_get and the *_sizes_get/prestat calls answer
// properly. TinyGo imports none of the latter.
function wasiImports(host) {
  const u32 = (ptr, v) => new DataView(host.memory.buffer).setUint32(ptr, v, true);
  const explicit = {
    clock_time_get: (id, precision, out) => {
      new DataView(host.memory.buffer).setBigUint64(out, BigInt(Date.now()) * 1000000n, true);
      return 0;
    },
    args_sizes_get: (argc, bufSize) => { u32(argc, 0); u32(bufSize, 0); return 0; },
    environ_sizes_get: (envc, bufSize) => { u32(envc, 0); u32(bufSize, 0); return 0; },
    // 8 = EBADF: no preopened directories, so the scan stops immediately.
    fd_prestat_get: () => 8,
    fd_prestat_dir_name: () => 8,
    fd_write: (fd, iovs, iovsLen, nwritten) => {
      const mem = new Uint8Array(host.memory.buffer);
      const view = new DataView(host.memory.buffer);
      let total = 0;
      for (let i = 0; i < iovsLen; i++) {
        const ptr = view.getUint32(iovs + i * 8, true), len = view.getUint32(iovs + i * 8 + 4, true);
        if (fd <= 2) console.error(dec.decode(mem.subarray(ptr, ptr + len)).replace(/\n$/, ""));
        total += len;
      }
      view.setUint32(nwritten, total, true);
      return 0;
    },
    proc_exit: (code) => { throw new Error("mu wasm exited with code " + code); },
    random_get: (ptr, len) => {
      const mem = new Uint8Array(host.memory.buffer, ptr, len);
      if (globalThis.crypto?.getRandomValues) globalThis.crypto.getRandomValues(mem);
      else mem.fill(0);
      return 0;
    },
  };
  return {
    wasi_snapshot_preview1: new Proxy(explicit, {
      get: (t, name) => t[name] ?? (() => 0),
    }),
  };
}

function makeApi(ex) {
  // One cached view over guest memory, re-created only when growth detaches
  // the old ArrayBuffer. The guest's .buffer MUST be re-checked after any
  // call that can grow memory (mu_reserve and the entry points themselves).
  let mem = new Uint8Array(ex.memory.buffer);

  // Base of the staging area, and the largest reservation made so far. The
  // guest only reallocates its input buffer when asked for more than it
  // already holds, and nothing in the guest heap moves, so the base stays
  // valid and any call that fits within cap can skip the mu_reserve call.
  let base = 0, cap = -1;

  // Write one staged string at base+off and return its byte length. ASCII
  // strings — nearly every unit code and numeric value — go through a
  // charCodeAt loop (~8 ns for a typical 3-arg call vs ~90 ns for three
  // encodeInto calls, and no per-string subarray views). The first non-ASCII
  // char falls back to encodeInto for that string, which rewrites the ASCII
  // prefix identically.
  function putStr(s, off) {
    for (let i = 0; i < s.length; i++) {
      const c = s.charCodeAt(i);
      if (c > 127) return enc.encodeInto(s, mem.subarray(base + off)).written;
      mem[base + off + i] = c;
    }
    return s.length;
  }

  // Pack the arguments contiguously into the guest's input buffer and record
  // their (offset, length) pairs in st — no per-call [offset, length] tuple
  // arrays or spread calls. Reserve worst case up front (3 bytes per UTF-16
  // code unit covers any string: BMP chars take <= 3 bytes, a surrogate pair
  // 4 bytes for 2 code units), so the encodeInto fallback always fits.
  const st = new Uint32Array(6);
  function stage(...strs) {
    let n = 0;
    for (const s of strs) n += 3 * s.length;
    if (n > cap) { base = ex.mu_reserve(n); cap = n; }
    if (mem.buffer !== ex.memory.buffer) mem = new Uint8Array(ex.memory.buffer);
    let off = 0;
    for (let i = 0; i < strs.length; i++) {
      const len = putStr(strs[i], off);
      st[2 * i] = off;
      st[2 * i + 1] = len;
      off += len;
    }
  }

  // Decode a packed ptr<<32|len result. The guest reuses one output buffer,
  // so hot loops see the same (ptr, len) every call: cache that exact view
  // and rebuild it only when the pointer, length, or memory buffer changes.
  let rv = null, rp = -1, rl = -1;
  function read(packed) {
    const p = Number(packed >> 32n), l = Number(packed & 0xffffffffn);
    if (p !== rp || l !== rl || rv.buffer !== ex.memory.buffer) {
      rp = p; rl = l; rv = new Uint8Array(ex.memory.buffer, p, l);
    }
    return dec.decode(rv);
  }

  const lastError = () => new Error(read(ex.mu_last_error()));

  // Reading the one option off the object beats destructuring it with a
  // `= {}` default, which allocates a throwaway object on every call that
  // omits the argument — i.e. almost all of them.
  const mode = (o) => (o?.caseInsensitive ? 1 : 0);

  // The f64 path never reads guest memory on success, so no result view can
  // go stale; NaN is the error sentinel (see wasm/README.md).
  function convertF64(x, from, to, o) {
    stage(from, to);
    const r = ex.mu_convert_f64(mode(o), x, st[0], st[1], st[2], st[3]);
    if (r !== r) throw lastError();
    return r;
  }

  function convert(format, value, from, to, o) {
    stage(typeof value === "string" ? value : String(value), from, to);
    const r = ex.mu_convert(format, mode(o), st[0], st[1], st[2], st[3], st[4], st[5]);
    if (r === 0n) throw lastError();
    return read(r);
  }

  function validate(code, o) {
    stage(code);
    if (ex.mu_validate(mode(o), st[0], st[1]) === 0) throw lastError();
  }

  function commensurable(a, b, o) {
    stage(a, b);
    const r = ex.mu_commensurable(mode(o), st[0], st[1], st[2], st[3]);
    if (r === 0) throw lastError();
    return r === 2;
  }

  return {
    convert: convertF64,
    convertString: (v, f, t, o) => convert(0, v, f, t, o),
    convertRational: (v, f, t, o) => convert(1, v, f, t, o),
    convertDecimal: (v, f, t, o) => convert(2, v, f, t, o),
    validate,
    commensurable,
  };
}
