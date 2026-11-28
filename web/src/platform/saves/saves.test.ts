import { IDBFactory } from "fake-indexeddb";
import { describe, expect, it } from "vitest";

import { type FilesystemApi, filesystemBlobs } from "../capacitor/filesystem";
import type { SaveMeta } from "../types";
import { idbBlobs } from "../web/idb";
import { type BlobStore, createRollingSaveStore, memoryBlobs } from "./rolling";
import { uuidv7 } from "./uuid";

const A = "0190f3a0-0000-7000-8000-000000000001";
const B = "0190f3a0-0000-7000-8000-000000000002";

const meta = (saveId: string, revision: number, updatedAt = revision): SaveMeta => ({
  saveId,
  revision,
  tick: revision * 24,
  day: revision,
  schemaVersion: 2,
  contentVersion: "c1",
  deviceId: "d",
  updatedAt,
  airlineName: "Air",
  homeCountry: "GB",
  cashCents: 100,
});

/** A fake Capacitor Filesystem plugin backed by a Map. */
function fakeFs(): FilesystemApi & { files: Map<string, string> } {
  const files = new Map<string, string>();
  const notFound = () => new Error("File does not exist.");
  return {
    files,
    writeFile: async (o) => {
      files.set(o.path, o.data as string);
      return { uri: o.path };
    },
    readFile: async (o) => {
      const data = files.get(o.path);
      if (data === undefined) throw notFound();
      return { data };
    },
    deleteFile: async (o) => {
      if (!files.delete(o.path)) throw notFound();
    },
    readdir: async (o) => {
      const names = [...files.keys()].filter((p) => p.startsWith(`${o.path}/`)).map((p) => p.slice(o.path.length + 1));
      if (names.length === 0) throw notFound();
      return { files: names.map((name) => ({ name, type: "file" as const, size: 0, mtime: 0, uri: name })) };
    },
  };
}

const backends: [string, () => BlobStore][] = [
  ["memory", () => memoryBlobs()],
  ["indexedDB", () => idbBlobs(new IDBFactory())],
  ["filesystem", () => filesystemBlobs(fakeFs())],
];

describe.each(backends)("BlobStore %s", (_, make) => {
  it("stores, lists and deletes bytes", async () => {
    const b = make();
    expect(await b.keys()).toEqual([]);
    expect(await b.get("x")).toBeUndefined();
    await b.put("b", new Uint8Array([1, 2, 255]));
    await b.put("a", new Uint8Array(70_000).fill(7));
    expect(await b.keys()).toEqual(["a", "b"]);
    expect(await b.get("b")).toEqual(new Uint8Array([1, 2, 255]));
    expect((await b.get("a"))?.length).toBe(70_000);
    await b.delete("b");
    await b.delete("missing");
    expect(await b.keys()).toEqual(["a"]);
  });
});

describe("rolling SaveStore", () => {
  it("keeps the newest three revisions per save", async () => {
    const blobs = memoryBlobs();
    const s = createRollingSaveStore(blobs);
    for (let r = 1; r <= 5; r++) {
      await s.write(meta(A, r), new Uint8Array([r]));
    }
    await s.write(meta(B, 1, 10), new Uint8Array([9]));
    expect((await s.revisions(A)).map((m) => m.revision)).toEqual([5, 4, 3]);
    expect(await s.read(A, 1)).toBeUndefined();
    expect(await s.read(A, 5)).toEqual(new Uint8Array([5]));
    expect((await s.list()).map((m) => [m.saveId, m.revision])).toEqual([
      [B, 1],
      [A, 5],
    ]);
    expect(blobs.map.size).toBe(8);

    await s.remove(A);
    expect((await s.list()).map((m) => m.saveId)).toEqual([B]);
    expect([...blobs.map.keys()].some((k) => k.startsWith(A))).toBe(false);
  });

  it("ignores incomplete revisions and unreadable metadata", async () => {
    const blobs = memoryBlobs();
    const s = createRollingSaveStore(blobs);
    await s.write(meta(A, 1), new Uint8Array([1]));
    await blobs.put(`${A}_2.save`, new Uint8Array([2])); // crashed before metadata
    await blobs.put(`${A}_3.meta`, new TextEncoder().encode("{broken"));
    await blobs.put("other.txt", new Uint8Array());
    expect((await s.revisions(A)).map((m) => m.revision)).toEqual([1]);
  });

  it("creates the device ID once", async () => {
    const s = createRollingSaveStore(memoryBlobs());
    const id = await s.deviceId();
    expect(id).toMatch(/^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/);
    expect(await s.deviceId()).toBe(id);
  });
});

describe("filesystemBlobs", () => {
  it("rethrows errors other than a missing file", async () => {
    const boom = async () => {
      throw new Error("disk full");
    };
    const fs = { ...fakeFs(), readFile: boom, deleteFile: boom, readdir: boom };
    const b = filesystemBlobs(fs);
    await expect(b.get("x")).rejects.toThrow("disk full");
    await expect(b.delete("x")).rejects.toThrow("disk full");
    await expect(b.keys()).rejects.toThrow("disk full");
  });

  it("reads Blob results from the web implementation", async () => {
    const fs = { ...fakeFs(), readFile: async () => ({ data: new Blob([new Uint8Array([4, 5])]) }) };
    expect(await filesystemBlobs(fs).get("x")).toEqual(new Uint8Array([4, 5]));
  });
});

describe("uuidv7", () => {
  it("encodes the timestamp, version and variant", () => {
    const id = uuidv7(0x0190f3a01234, (b) => b.fill(0xff));
    expect(id).toBe("0190f3a0-1234-7fff-bfff-ffffffffffff");
    expect(uuidv7(1, (b) => b.fill(0))).toBe("00000000-0001-7000-8000-000000000000");
    expect(uuidv7() < uuidv7(Date.now() + 1000)).toBe(true);
  });
});
