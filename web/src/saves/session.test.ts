import { describe, expect, it } from "vitest";

import { createRollingSaveStore, memoryBlobs } from "../platform/saves/rolling";
import type { SaveStore } from "../platform/types";
import type { SimView } from "../worker/protocol";
import { SaveSession } from "./session";

const view = (tick: number): SimView => ({
  tick,
  day: Math.floor(tick / 24),
  speed: 1,
  cashCents: tick * 100,
  airlineName: "Air",
  homeCountry: "GB",
  contentVersion: "c1",
  schemaVersion: 2,
});

function clock() {
  let t = 1_700_000_000_000;
  return () => (t += 1000);
}

describe("SaveSession", () => {
  it("writes numbered revisions with metadata, in order", async () => {
    const store = createRollingSaveStore(memoryBlobs());
    const s = new SaveSession(store, clock());
    await s.persist(view(1), new Uint8Array([0])); // no game yet: ignored
    expect(await store.list()).toEqual([]);

    s.startNew();
    s.onInit();
    const writes = [1, 2, 3, 4].map((r) => s.persist(view(r * 24), new Uint8Array([r])));
    await Promise.all(writes);
    const [latest] = await store.list();
    expect(latest).toMatchObject({ revision: 4, tick: 96, day: 4, cashCents: 9600, schemaVersion: 2, contentVersion: "c1", airlineName: "Air", homeCountry: "GB" });
    expect(latest?.deviceId).toBe(await store.deviceId());
    expect((await store.revisions(latest?.saveId ?? "")).map((m) => m.revision)).toEqual([4, 3, 2]);
  });

  it("continues the newest save after older copies, numbering above all kept ones", async () => {
    const store = createRollingSaveStore(memoryBlobs());
    const first = new SaveSession(store, clock());
    first.startNew();
    first.onInit();
    for (let r = 1; r <= 3; r++) await first.persist(view(r), new Uint8Array([r]));

    const s = new SaveSession(store, clock());
    expect(s.isLoading).toBe(false);
    expect(await s.firstLoad()).toEqual(new Uint8Array([3]));
    expect(s.isLoading).toBe(true);
    // Revision 3 is corrupt: the Worker says loadFailed, so try revision 2.
    expect(await s.nextLoad()).toEqual(new Uint8Array([2]));
    s.onInit();
    expect(s.isLoading).toBe(false);
    await s.persist(view(9), new Uint8Array([9]));
    const [latest] = await store.list();
    expect(latest?.revision).toBe(4);
    expect(await store.read(latest?.saveId ?? "", 4)).toEqual(new Uint8Array([9]));
  });

  it("runs out of copies, and finds nothing on a fresh install", async () => {
    const store = createRollingSaveStore(memoryBlobs());
    expect(await new SaveSession(store).firstLoad()).toBeUndefined();

    const w = new SaveSession(store, clock());
    w.startNew();
    w.onInit();
    await w.persist(view(1), new Uint8Array([1]));
    const s = new SaveSession(store, clock());
    await s.firstLoad();
    expect(await s.nextLoad()).toBeUndefined();
    expect(s.isLoading).toBe(false);
  });

  it("skips copies whose data is missing", async () => {
    const inner = createRollingSaveStore(memoryBlobs());
    const w = new SaveSession(inner, clock());
    w.startNew();
    w.onInit();
    await w.persist(view(1), new Uint8Array([1]));
    await w.persist(view(2), new Uint8Array([2]));
    const store: SaveStore = { ...inner, read: async (id, rev) => (rev === 2 ? undefined : inner.read(id, rev)) };
    expect(await new SaveSession(store).firstLoad()).toEqual(new Uint8Array([1]));
  });

  it("a new game gets a new save ID and keeps the old save", async () => {
    const store = createRollingSaveStore(memoryBlobs());
    const s = new SaveSession(store, clock());
    s.startNew();
    s.onInit();
    await s.persist(view(1), new Uint8Array([1]));
    s.startNew();
    s.onInit();
    await s.persist(view(2), new Uint8Array([2]));
    const list = await store.list();
    expect(list).toHaveLength(2);
    expect(list.map((m) => m.revision)).toEqual([1, 1]);
  });

  it("keeps writing after a failed write", async () => {
    const inner = createRollingSaveStore(memoryBlobs());
    let fail = true;
    const store: SaveStore = {
      ...inner,
      write: async (m, d) => {
        if (fail) {
          fail = false;
          throw new Error("quota");
        }
        return inner.write(m, d);
      },
    };
    const s = new SaveSession(store, clock());
    s.startNew();
    s.onInit();
    await expect(s.persist(view(1), new Uint8Array([1]))).rejects.toThrow("quota");
    await s.persist(view(2), new Uint8Array([2]));
    expect((await inner.list())[0]?.revision).toBe(2);
  });

  it("keeps saving to the running game until a new game has started", async () => {
    const store = createRollingSaveStore(memoryBlobs());
    const s = new SaveSession(store, clock());
    s.startNew();
    s.onInit();
    await s.persist(view(1), new Uint8Array([1]));
    s.startNew(); // e.g. rejected by validation: no init follows
    await s.persist(view(2), new Uint8Array([2]));
    expect((await store.list()).map((m) => m.revision)).toEqual([2]);
    s.onInit();
    await s.persist(view(0), new Uint8Array([0]));
    expect((await store.list()).map((m) => m.revision)).toEqual([1, 2]);
    s.onInit(); // a resync init changes nothing
    await s.persist(view(3), new Uint8Array([3]));
    expect((await store.list()).map((m) => m.revision)).toEqual([2, 2]);
  });
});
