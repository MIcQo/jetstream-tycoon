import type { BlobStore } from "../saves/rolling";

const STORE = "blobs";

function request<T>(r: IDBRequest<T>): Promise<T> {
  return new Promise((resolve, reject) => {
    r.onsuccess = () => resolve(r.result);
    r.onerror = () => reject(r.error ?? new Error("IndexedDB request failed"));
  });
}

/** A BlobStore in one IndexedDB object store (web saves, TECH_DESIGN §9). */
export function idbBlobs(factory: IDBFactory, dbName = "jetstream-saves"): BlobStore {
  let db: Promise<IDBDatabase> | undefined;
  const open = () => {
    db ??= new Promise((resolve, reject) => {
      const r = factory.open(dbName, 1);
      r.onupgradeneeded = () => r.result.createObjectStore(STORE);
      r.onsuccess = () => resolve(r.result);
      r.onerror = () => reject(r.error ?? new Error("IndexedDB open failed"));
    });
    return db;
  };
  const tx = async (mode: IDBTransactionMode) => (await open()).transaction(STORE, mode).objectStore(STORE);
  return {
    put: async (key, data) => void (await request((await tx("readwrite")).put(data.slice(), key))),
    get: async (key) => {
      const v: unknown = await request((await tx("readonly")).get(key));
      return v instanceof Uint8Array ? v : undefined;
    },
    delete: async (key) => void (await request((await tx("readwrite")).delete(key))),
    keys: async () => (await request((await tx("readonly")).getAllKeys())).map(String).sort(),
  };
}
