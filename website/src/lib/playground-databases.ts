/**
 * Project databases are binary, so they are kept in IndexedDB next to the
 * text draft in localStorage. Like empty folders, they stay in this browser:
 * rooms and share links carry source only.
 */
import { safeSourcePath } from "./playground-files.ts";

const name = "gopherforge-playground",
  store = "databases";
export const maximumStoredBytes = 64 * 1024 * 1024;

function open(): Promise<IDBDatabase> {
  return new Promise((resolve, reject) => {
    const request = indexedDB.open(name, 1);
    request.onupgradeneeded = () => request.result.createObjectStore(store);
    request.onsuccess = () => resolve(request.result);
    request.onerror = () => reject(request.error);
  });
}

/** Keeps only entries that are safe paths holding byte arrays. */
export function validDatabases(value: unknown): Record<string, Uint8Array> {
  if (!value || typeof value !== "object") return {};
  const out: Record<string, Uint8Array> = {};
  let total = 0;
  for (const [path, bytes] of Object.entries(value).slice(0, 16)) {
    if (!safeSourcePath(path) || !(bytes instanceof Uint8Array)) continue;
    if ((total += bytes.length) > maximumStoredBytes) break;
    out[path] = bytes;
  }
  return out;
}

export async function readDatabases(key = "local"): Promise<Record<string, Uint8Array>> {
  const db = await open();
  try {
    return await new Promise((resolve, reject) => {
      const request = db.transaction(store).objectStore(store).get(key);
      request.onsuccess = () => resolve(validDatabases(request.result));
      request.onerror = () => reject(request.error);
    });
  } finally {
    db.close();
  }
}

export async function writeDatabases(value: Record<string, Uint8Array>, key = "local") {
  const total = Object.values(value).reduce((n, b) => n + b.length, 0);
  if (total > maximumStoredBytes)
    throw new Error("Project databases are limited to 64 MiB in this browser.");
  const db = await open();
  try {
    await new Promise<void>((resolve, reject) => {
      const transaction = db.transaction(store, "readwrite");
      transaction.objectStore(store).put(value, key);
      transaction.oncomplete = () => resolve();
      transaction.onerror = () => reject(transaction.error);
      transaction.onabort = () => reject(transaction.error);
    });
  } finally {
    db.close();
  }
}
