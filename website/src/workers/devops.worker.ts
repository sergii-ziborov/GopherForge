import { gunzipSync } from "fflate";
import manifest from "../lib/devops-shell.json";
import { runShell, type ShellState } from "../lib/devops-shell";

/**
 * Runs the DevOps shell off the main thread. A prompt that never ends (an
 * endless loop, a long sleep) is stopped by terminating this worker; the page
 * keeps the state from before that prompt.
 */
const scope = self as unknown as {
  location: Location;
  postMessage: (data: unknown) => void;
  onmessage: ((event: MessageEvent) => void) | null;
};

async function sha256(bytes: Uint8Array) {
  const digest = await crypto.subtle.digest("SHA-256", new Uint8Array(bytes));
  return [...new Uint8Array(digest)].map((b) => b.toString(16).padStart(2, "0")).join("");
}

let module: Promise<WebAssembly.Module> | undefined;

async function load(): Promise<WebAssembly.Module> {
  const url = new URL(manifest.url, scope.location.origin).href;
  let cache: Cache | undefined;
  try {
    cache = await caches.open("gopherforge-devops-" + manifest.sha256.slice(0, 16));
  } catch {}
  let packed: Uint8Array | undefined;
  const cached = await cache?.match(url);
  if (cached) {
    const data = new Uint8Array(await cached.arrayBuffer());
    if (data.length === manifest.bytes && (await sha256(data)) === manifest.sha256) packed = data;
    else await cache?.delete(url);
  }
  if (!packed) {
    scope.postMessage({ type: "stage", label: `Downloading the terminal · ${(manifest.bytes / 1048576).toFixed(1)} MiB` });
    const response = await fetch(url, { cache: "no-store", credentials: "omit", redirect: "error" });
    if (!response.ok) throw new Error("The terminal could not be downloaded. Check the connection and retry.");
    const data = new Uint8Array(await response.arrayBuffer());
    if (data.length !== manifest.bytes || (await sha256(data)) !== manifest.sha256)
      throw new Error("The terminal download failed its integrity check. Retry.");
    packed = data;
    try {
      await cache?.put(url, new Response(new Uint8Array(data)));
    } catch {}
  }
  scope.postMessage({ type: "stage", label: "Starting the terminal" });
  const wasm = gunzipSync(packed);
  if (wasm.length !== manifest.expandedBytes || (await sha256(wasm)) !== manifest.expandedSHA256)
    throw new Error("The terminal failed its integrity check. Retry.");
  return WebAssembly.compile(new Uint8Array(wasm));
}

scope.onmessage = async (event: MessageEvent) => {
  const data = event.data as { id: number; source: string; state: ShellState; probes: string[] };
  try {
    module ??= load();
    const compiled = await module.catch((e) => {
      module = undefined;
      throw e;
    });
    const result = runShell(compiled, data.source, data.state, data.probes);
    scope.postMessage({ type: "result", id: data.id, result });
  } catch (e) {
    scope.postMessage({ type: "error", id: data.id, message: e instanceof Error ? e.message : String(e) });
  }
};
