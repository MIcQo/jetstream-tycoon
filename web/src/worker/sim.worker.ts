// Simulation Worker entry: loads sim.wasm and drives it ~4 times per second.
import { type Controller, createController } from "./controller";
import type { FromWorker, ToWorker } from "./protocol";
import { loadWasmBridge } from "./wasm-loader";

const PULSE_MS = 250;

let controller: Controller | undefined;
const pending: ToWorker[] = [];

loadWasmBridge("/wasm_exec.js", "/sim.wasm").then(
  (bridge) => {
    controller = createController(bridge, (msg: FromWorker, transfer: Transferable[] = []) => self.postMessage(msg, transfer));
    for (const msg of pending.splice(0)) controller.handle(msg);
    setInterval(() => controller?.pulse(performance.now()), PULSE_MS);
  },
  (err: unknown) => {
    // Logged once with the reason; the UI shows errors.sim.load_failed.
    console.error("Simulation failed to load:", err);
    self.postMessage({ kind: "error", errorKey: "errors.sim.load_failed" } satisfies FromWorker);
  },
);

self.onmessage = (e: MessageEvent<ToWorker>) => {
  if (controller) controller.handle(e.data);
  else pending.push(e.data); // handled in order once sim.wasm is ready
};
