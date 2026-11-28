import type { SaveMeta, SaveStore } from "../types";
import { uuidv7 } from "./uuid";

/** A flat key → bytes store. IndexedDB and Capacitor Filesystem implement it. */
export interface BlobStore {
  put(key: string, data: Uint8Array): Promise<void>;
  get(key: string): Promise<Uint8Array | undefined>;
  delete(key: string): Promise<void>;
  keys(): Promise<string[]>;
}

/** Rolling copies kept per save (TECH_DESIGN §9). */
export const KEEP_REVISIONS = 3;

const DEVICE_KEY = "device.id";
const META = /^([0-9a-f-]{36})_(\d+)\.meta$/;

const dataKey = (saveId: string, revision: number) => `${saveId}_${revision}.save`;
const metaKey = (saveId: string, revision: number) => `${saveId}_${revision}.meta`;

const enc = new TextEncoder();
const dec = new TextDecoder();

/**
 * Builds a SaveStore on a BlobStore. A revision is written data first, then
 * metadata, so a revision only appears in list() once it is complete; older
 * revisions beyond `keep` are removed afterwards.
 */
export function createRollingSaveStore(blobs: BlobStore, keep: number = KEEP_REVISIONS): SaveStore {
  const allMeta = async (): Promise<SaveMeta[]> => {
    const out: SaveMeta[] = [];
    for (const key of await blobs.keys()) {
      if (!META.test(key)) continue;
      const raw = await blobs.get(key);
      if (raw === undefined) continue;
      try {
        out.push(JSON.parse(dec.decode(raw)) as SaveMeta);
      } catch {
        // Unreadable metadata: that revision is skipped; others still load.
      }
    }
    return out.sort((a, b) => b.updatedAt - a.updatedAt || b.revision - a.revision);
  };

  const revisions = async (saveId: string) => (await allMeta()).filter((m) => m.saveId === saveId).sort((a, b) => b.revision - a.revision);

  const dropRevision = async (saveId: string, revision: number) => {
    await blobs.delete(metaKey(saveId, revision));
    await blobs.delete(dataKey(saveId, revision));
  };

  return {
    async write(meta, data) {
      await blobs.put(dataKey(meta.saveId, meta.revision), data);
      await blobs.put(metaKey(meta.saveId, meta.revision), enc.encode(JSON.stringify(meta)));
      for (const old of (await revisions(meta.saveId)).slice(keep)) {
        await dropRevision(old.saveId, old.revision);
      }
    },
    async list() {
      const seen = new Set<string>();
      const latest: SaveMeta[] = [];
      for (const m of await allMeta()) {
        if (seen.has(m.saveId)) continue;
        const newest = (await revisions(m.saveId))[0];
        if (newest) latest.push(newest);
        seen.add(m.saveId);
      }
      return latest;
    },
    revisions,
    read: (saveId, revision) => blobs.get(dataKey(saveId, revision)),
    async remove(saveId) {
      for (const m of await revisions(saveId)) {
        await dropRevision(m.saveId, m.revision);
      }
    },
    async deviceId() {
      const raw = await blobs.get(DEVICE_KEY);
      if (raw !== undefined) return dec.decode(raw);
      const id = uuidv7();
      await blobs.put(DEVICE_KEY, enc.encode(id));
      return id;
    },
  };
}

/** An in-memory BlobStore, for tests and as a fallback when storage is unavailable. */
export function memoryBlobs(): BlobStore & { map: Map<string, Uint8Array> } {
  const map = new Map<string, Uint8Array>();
  return {
    map,
    put: async (k, v) => void map.set(k, v.slice()),
    get: async (k) => map.get(k)?.slice(),
    delete: async (k) => void map.delete(k),
    keys: async () => [...map.keys()].sort(),
  };
}
