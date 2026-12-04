import { encode } from "@msgpack/msgpack";
import { describe, expect, it, vi } from "vitest";

import { createRollingSaveStore, memoryBlobs } from "../platform/saves/rolling";
import type { ErrorReporter } from "../platform/sentry";
import type { FromWorker, SimView, ToWorker } from "../worker/protocol";
import { GameSession, MAX_NOTIFICATIONS, type WorkerPort } from "./session";
import { Store } from "./store";

const view: SimView = { tick: 0, day: 0, speed: 1, cashCents: 100 };
const snap = (tick: number) => encode({ full: true, tick, changed: { airlines: { P: { id: "P" } } }, deleted: {}, flights: [] });

function fakeWorker() {
  const sent: ToWorker[] = [];
  const w: WorkerPort & { sent: ToWorker[]; reply(msg: FromWorker): void; terminated: boolean } = {
    sent,
    onmessage: null,
    terminated: false,
    postMessage: (msg) => sent.push(msg),
    terminate() {
      this.terminated = true;
    },
    reply(msg) {
      this.onmessage?.({ data: msg } as MessageEvent<FromWorker>);
    },
  };
  return w;
}

const reporter = (): ErrorReporter => ({ simError: vi.fn(), simReports: vi.fn() }) as unknown as ErrorReporter;

function setup() {
  const w = fakeWorker();
  const rep = reporter();
  const g = new GameSession(w, createRollingSaveStore(memoryBlobs()), rep, () => 42);
  return { w, g, rep };
}

describe("GameSession", () => {
  it("shows the new-game screen without a save, then starts a game", async () => {
    const { w, g } = setup();
    g.start();
    await vi.waitFor(() => expect(g.store.get().screen).toBe("newGame"));
    expect(w.sent).toContainEqual({ kind: "homeOptions" });
    w.reply({ kind: "homeOptions", options: [] });
    expect(g.store.get().options).toEqual([]);

    g.newGame({ seed: 1, airlineName: "A", homeCountry: "GB", difficulty: "normal" });
    w.reply({ kind: "init", seq: 1, view, buf: snap(0) });
    const s = g.store.get();
    expect(s.screen).toBe("game");
    expect(s.view).toEqual(view);
    expect(s.world?.collections.airlines?.P).toEqual({ id: "P" });
    expect(s.updatedAt).toBe(42);
    // The catalog is requested once after the first init.
    const q = w.sent.find((m) => m.kind === "query");
    expect(q).toMatchObject({ query: { type: "catalog" } });
    if (q?.kind === "query") w.reply({ kind: "queryResult", id: q.id, result: { planes: [], airportLevels: [] } });
    await vi.waitFor(() => expect(g.store.get().catalog).toEqual({ planes: [], airportLevels: [] }));
  });

  it("resolves commands and queries, and shows command errors", async () => {
    const { w, g } = setup();
    const ok = g.command({ type: "buyCountry", country: "FR" });
    const bad = g.command({ type: "buyCountry", country: "GB" });
    const [c1, c2] = w.sent.filter((m) => m.kind === "command");
    if (c1?.kind !== "command" || c2?.kind !== "command") throw new Error("no commands sent");
    w.reply({ kind: "commandResult", id: c2.id, ok: false, errorKey: "errors.cmd.country_owned" });
    w.reply({ kind: "commandResult", id: c1.id, ok: true });
    expect(await ok).toEqual({ ok: true });
    expect(await bad).toEqual({ ok: false, errorKey: "errors.cmd.country_owned" });
    expect(g.store.get().errorKey).toBe("errors.cmd.country_owned");
    // The accepted command applies by the next update: quotes refresh then.
    expect(g.store.get().version).toBe(0);
    w.reply({ kind: "init", seq: 1, view, buf: snap(0) });
    expect(g.store.get().version).toBe(1);
    w.reply({ kind: "update", seq: 2, view, notifications: [], buf: encode({ full: false, tick: 1, changed: {}, deleted: {}, flights: [] }) });
    expect(g.store.get().version).toBe(1);
    g.dismissError();
    expect(g.store.get().errorKey).toBeUndefined();

    const before = w.sent.length;
    const fc = g.query({ type: "routeForecast", from: "LHR", to: "EDI" });
    const fail = g.query({ type: "catalog" });
    const [q1, q2] = w.sent.slice(before).filter((m) => m.kind === "query");
    if (q1?.kind !== "query" || q2?.kind !== "query") throw new Error("no queries sent");
    w.reply({ kind: "queryResult", id: q1.id, result: { ok: true, km: 530 } });
    w.reply({ kind: "queryResult", id: q2.id, error: "boom" });
    expect(await fc).toEqual({ ok: true, km: 530 });
    await expect(fail).rejects.toThrow("boom");
    // A late or unknown answer is ignored.
    w.reply({ kind: "queryResult", id: 999, result: 1 });
  });

  it("keeps the last notifications and resyncs on a gap", () => {
    const { w, g } = setup();
    w.reply({ kind: "init", seq: 1, view, buf: snap(0) });
    const empty = encode({ full: false, tick: 1, changed: {}, deleted: {}, flights: [] });
    for (let i = 0; i < MAX_NOTIFICATIONS + 3; i++) {
      w.reply({ kind: "update", seq: 2 + i, view, notifications: [{ key: `k${i}` }], buf: empty });
    }
    const n = g.store.get().notifications;
    expect(n).toHaveLength(MAX_NOTIFICATIONS);
    expect(n.at(-1)?.key).toBe(`k${MAX_NOTIFICATIONS + 2}`);
    w.reply({ kind: "update", seq: 99, view, notifications: [], buf: empty });
    expect(g.store.get().world).toBeUndefined();
    expect(w.sent.filter((m) => m.kind === "resync")).toHaveLength(1);
    w.reply({ kind: "update", seq: 100, view, notifications: [], buf: empty });
    expect(w.sent.filter((m) => m.kind === "resync")).toHaveLength(1); // asked once
  });

  it("handles errors, reports, saves, background and navigation", async () => {
    const { w, g, rep } = setup();
    w.reply({ kind: "error", errorKey: "errors.sim.internal", report: { message: "x", seed: 1, tick: 2, recentCommands: [] } });
    expect(g.store.get().errorKey).toBe("errors.sim.internal");
    expect(rep.simError).toHaveBeenCalled();
    w.reply({ kind: "simReports", reports: [] });
    expect(rep.simReports).toHaveBeenCalled();
    g.backToGame(); // no game yet: stays
    expect(g.store.get().screen).toBe("loading");
    w.reply({ kind: "init", seq: 1, view, buf: snap(0) });
    g.showNewGame();
    g.backToGame();
    expect(g.store.get().screen).toBe("game");
    g.setSpeed(4);
    g.background();
    expect(w.sent.slice(-3)).toEqual([{ kind: "setSpeed", speed: 4 }, { kind: "setSpeed", speed: 0 }, { kind: "save" }]);
    w.reply({ kind: "save", view, buf: new Uint8Array([1]) });
    w.reply({ kind: "loadFailed", message: "corrupt" });
    await vi.waitFor(() => expect(g.store.get().errorKey).toBe("errors.save.unreadable"));
    g.dispose();
    expect(w.terminated).toBe(true);
  });

  it("falls back to a new game when the save store fails", async () => {
    const w = fakeWorker();
    const rep = reporter();
    const broken = { ...createRollingSaveStore(memoryBlobs()), list: () => Promise.reject(new Error("disk")) };
    const g = new GameSession(w, broken, rep);
    g.start();
    await vi.waitFor(() => expect(g.store.get().screen).toBe("newGame"));
    expect(rep.simError).toHaveBeenCalled();
  });
});

describe("Store", () => {
  it("patches state and notifies subscribers until they unsubscribe", () => {
    const s = new Store({ a: 1, b: "x" });
    const seen: number[] = [];
    const off = s.subscribe(() => seen.push(s.get().a));
    s.set({ a: 2 });
    off();
    s.set({ a: 3 });
    expect(seen).toEqual([2]);
    expect(s.get()).toEqual({ a: 3, b: "x" });
  });
});
