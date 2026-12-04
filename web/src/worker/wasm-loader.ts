import { jsonBridge, type RawSimApi, type SimBridge } from "./bridge";

interface GoRuntime {
  importObject: WebAssembly.Imports;
  run(instance: WebAssembly.Instance): Promise<void>;
}

declare global {
  // Set by wasm_exec.js (Go runtime glue) and by sim.wasm's main.
  var Go: (new () => GoRuntime) | undefined;
  var jetstreamSim: RawSimApi | undefined;
}

/** How long sim.wasm may take to register its API after starting. */
export const REGISTER_TIMEOUT_MS = 10_000;

/**
 * Waits until get() returns a value. Fails if `exited` settles first (the Go
 * program ended, e.g. after a panic it printed to the console) or after
 * timeoutMs. Some wasm_exec.js versions start the Go program after an await,
 * so the API is not always there right after go.run() returns.
 */
export async function waitForApi<T>(
  get: () => T | undefined,
  exited: Promise<unknown>,
  timeoutMs: number = REGISTER_TIMEOUT_MS,
  sleep: (ms: number) => Promise<void> = (ms) => new Promise((r) => setTimeout(r, ms)),
): Promise<T> {
  let ended = false;
  exited.then(
    () => (ended = true),
    () => (ended = true),
  );
  for (let waited = 0; ; waited += 10) {
    const api = get();
    if (api !== undefined) return api;
    if (ended) throw new Error("sim.wasm exited before registering jetstreamSim (see the Go output above)");
    if (waited >= timeoutMs) throw new Error(`sim.wasm did not register jetstreamSim within ${timeoutMs} ms`);
    await sleep(10);
  }
}

/** Loads Go's wasm_exec.js and sim.wasm, and waits until the bridge API is registered. */
export async function loadWasmBridge(wasmExecUrl: string, wasmUrl: string): Promise<SimBridge> {
  // An absolute URL: Vite's dev server rejects imports of root-relative files in
  // public/ ("should not be imported from source code"), but leaves full URLs alone.
  await import(/* @vite-ignore */ new URL(wasmExecUrl, self.location.href).href);
  const GoCtor = globalThis.Go;
  if (!GoCtor) {
    throw new Error("wasm_exec.js did not define Go");
  }
  const go = new GoCtor();
  const { instance } = await WebAssembly.instantiateStreaming(fetch(wasmUrl), go.importObject);
  const exited = go.run(instance);
  return jsonBridge(await waitForApi(() => globalThis.jetstreamSim, exited));
}
