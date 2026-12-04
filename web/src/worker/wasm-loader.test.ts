import { describe, expect, it } from "vitest";

import { waitForApi } from "./wasm-loader";

const never = new Promise<void>(() => {});
const tick = () => Promise.resolve();

describe("waitForApi", () => {
  it("returns the API when it is already registered", async () => {
    await expect(waitForApi(() => "api", never, 100, tick)).resolves.toBe("api");
  });

  it("waits for an API registered after an await", async () => {
    let calls = 0;
    await expect(waitForApi(() => (++calls >= 3 ? "late" : undefined), never, 100, tick)).resolves.toBe("late");
    expect(calls).toBe(3);
  });

  it("fails when the Go program exits first", async () => {
    await expect(waitForApi(() => undefined, Promise.resolve(), 100, tick)).rejects.toThrow("exited before registering");
    await expect(waitForApi(() => undefined, Promise.reject(new Error("x")), 100, tick)).rejects.toThrow("exited before registering");
  });

  it("times out", async () => {
    await expect(waitForApi(() => undefined, never, 30, tick)).rejects.toThrow("within 30 ms");
  });

  it("uses a real timer by default", async () => {
    let n = 0;
    await expect(waitForApi(() => (++n > 1 ? 1 : undefined), never)).resolves.toBe(1);
  });
});
