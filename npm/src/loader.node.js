// Node/Bun/Deno: read the bundled module off disk. Node's fetch does not
// support file: URLs, so the web loader's URL hand-off will not do here.

import { readFile } from "node:fs/promises";

export const wasmURL = new URL("../mu.wasm", import.meta.url);

export function wasmSource() {
  return readFile(wasmURL);
}
