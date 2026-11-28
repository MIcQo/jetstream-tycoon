import { Directory, type FilesystemPlugin } from "@capacitor/filesystem";

import type { BlobStore } from "../saves/rolling";

const DIR = "saves";

export type FilesystemApi = Pick<FilesystemPlugin, "writeFile" | "readFile" | "deleteFile" | "readdir">;

function toBase64(data: Uint8Array): string {
  let s = "";
  for (let i = 0; i < data.length; i += 0x8000) {
    s += String.fromCharCode(...data.subarray(i, i + 0x8000));
  }
  return btoa(s);
}

function fromBase64(b64: string): Uint8Array {
  const s = atob(b64);
  const out = new Uint8Array(s.length);
  for (let i = 0; i < s.length; i++) out[i] = s.charCodeAt(i);
  return out;
}

const missing = (err: unknown) => err instanceof Error && /not exist|no such file|not found/i.test(err.message);

/**
 * A BlobStore of files in the app data directory (iOS/Android saves). The data
 * directory is not evicted like WebView storage (TECH_DESIGN §9).
 */
export function filesystemBlobs(fs: FilesystemApi): BlobStore {
  const path = (key: string) => `${DIR}/${key}`;
  return {
    put: async (key, data) => {
      await fs.writeFile({ path: path(key), data: toBase64(data), directory: Directory.Data, recursive: true });
    },
    get: async (key) => {
      try {
        const { data } = await fs.readFile({ path: path(key), directory: Directory.Data });
        return typeof data === "string" ? fromBase64(data) : new Uint8Array(await data.arrayBuffer());
      } catch (err) {
        if (missing(err)) return undefined;
        throw err;
      }
    },
    delete: async (key) => {
      try {
        await fs.deleteFile({ path: path(key), directory: Directory.Data });
      } catch (err) {
        if (!missing(err)) throw err;
      }
    },
    keys: async () => {
      try {
        const { files } = await fs.readdir({ path: DIR, directory: Directory.Data });
        return files.filter((f) => f.type === "file").map((f) => f.name).sort();
      } catch (err) {
        if (missing(err)) return [];
        throw err;
      }
    },
  };
}
