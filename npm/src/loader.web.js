// Browsers and bundlers: hand the asset URL to instantiate(), which fetches
// it. Bundlers rewrite `new URL("...", import.meta.url)` to the emitted asset,
// so this works both unbundled and through Vite/webpack/esbuild.

export const wasmURL = new URL("../mu.wasm", import.meta.url);

export function wasmSource() {
  return wasmURL;
}
