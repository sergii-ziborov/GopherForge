import {
  WASI,
  File,
  Directory,
  OpenFile,
  PreopenDirectory,
  ConsoleStdout,
} from "@bjorn3/browser_wasi_shim";

/**
 * The DevOps shell of the app (packages/devops-shell), run in the browser.
 * Each prompt is one run: the request carries the source and the whole lab
 * state (files under /lab, variables, functions and the simulated world), and
 * the response carries the new state. Nothing leaves the browser.
 */
export type ShellState = {
  files: Record<string, string>;
  dirs: Record<string, boolean>;
  vars: Record<string, string>;
  cwd: string;
  funcs?: Record<string, string>;
  sim?: string;
};
export type ShellChunk = { text: string; error?: boolean };
export type ShellResult = {
  state: ShellState;
  stdout: string;
  stderr: string;
  status: number;
  incomplete?: boolean;
  output?: ShellChunk[];
  probes?: string[];
};
export type LabCheck = {
  description: string;
  path?: string;
  command?: string;
  equals?: string;
  contains?: string;
  sameAs?: string;
  sha256Of?: string;
};
export type Lab = {
  id: string;
  title: string;
  objective: string;
  instructions: string;
  initialFiles: Record<string, string>;
  starter: string;
  checks: LabCheck[];
  setup?: string;
  group: "devops" | "kubernetes" | "sandbox";
};

export const SOURCE_LIMIT = 16_384;

/** A fresh lab: its files under /lab and nothing else. */
export function initialState(files: Record<string, string> = {}): ShellState {
  const state: ShellState = { files: {}, dirs: { "/lab": true }, vars: {}, cwd: "/lab" };
  for (const [name, text] of Object.entries(files)) {
    const path = "/lab/" + name;
    state.files[path] = text;
    for (let p = path.slice(0, path.lastIndexOf("/")); p.startsWith("/lab/"); p = p.slice(0, p.lastIndexOf("/")))
      state.dirs[p] = true;
  }
  return state;
}

const safe = (path: string) =>
  path.length <= 256 &&
  !path.includes("\0") &&
  (path === "/lab" || path.startsWith("/lab/")) &&
  !path.split("/").some((part, i) => i > 0 && (part === "" || part === "." || part === ".."));

/** The limits the app enforces on a saved or returned state. */
export function validState(s: ShellState): boolean {
  const files = Object.entries(s.files ?? {}),
    dirs = Object.entries(s.dirs ?? {});
  return (
    files.length <= 96 &&
    files.length + dirs.length <= 128 &&
    Object.keys(s.vars ?? {}).length <= 64 &&
    Object.keys(s.funcs ?? {}).length <= 32 &&
    s.dirs?.["/lab"] === true &&
    s.dirs?.[s.cwd] === true &&
    dirs.every(([p, v]) => v === true && safe(p) && s.files[p] === undefined) &&
    files.every(([p, t]) => safe(p) && typeof t === "string" && t.length <= 65_536) &&
    (s.sim?.length ?? 0) <= 786_432
  );
}

/** Writes a file from the editor, creating its folders, as the app's editor does. */
export function writeFile(state: ShellState, path: string, text: string): ShellState {
  if (!safe(path) || path === "/lab" || state.dirs[path]) throw new Error("Files live under /lab.");
  if (new TextEncoder().encode(text).length > 65_536) throw new Error("A lab file can hold up to 64 KiB.");
  const next: ShellState = { ...state, files: { ...state.files, [path]: text }, dirs: { ...state.dirs } };
  for (let p = path.slice(0, path.lastIndexOf("/")); p.startsWith("/lab/"); p = p.slice(0, p.lastIndexOf("/")))
    next.dirs[p] = true;
  if (!validState(next)) throw new Error("The lab is full: 96 files at most.");
  return next;
}

export function resolvePath(cwd: string, name: string): string {
  const parts = (name.startsWith("/") ? name : cwd + "/" + name).split("/");
  const out: string[] = [];
  for (const p of parts) {
    if (!p || p === ".") continue;
    if (p === "..") out.pop();
    else out.push(p);
  }
  return "/" + out.join("/");
}

async function sha256Hex(bytes: Uint8Array): Promise<string> {
  const digest = await crypto.subtle.digest("SHA-256", new Uint8Array(bytes));
  return [...new Uint8Array(digest)].map((b) => b.toString(16).padStart(2, "0")).join("");
}

/** The commands a lab's command checks run after each prompt, in order. */
export const probesOf = (lab: Pick<Lab, "checks">) =>
  lab.checks.flatMap((c) => (c.command ? [c.command] : []));

/** Each check of the lab against the state and the probes of the last run, as the app grades it. */
export async function gradeLab(
  lab: Pick<Lab, "checks" | "initialFiles">,
  state: ShellState,
  probes: string[] | undefined,
): Promise<boolean[]> {
  let index = 0;
  const out: boolean[] = [];
  for (const check of lab.checks) {
    if (check.command) {
      const output = probes?.[index++];
      if (output === undefined) out.push(false);
      else if (check.equals !== undefined) out.push(output === check.equals.trim());
      else if (check.contains !== undefined) out.push(output.includes(check.contains));
      else out.push(output !== "");
      continue;
    }
    const text = state.files["/lab/" + (check.path ?? "")];
    if (text === undefined) out.push(false);
    else if (check.equals !== undefined) out.push(text === check.equals);
    else if (check.sameAs !== undefined) out.push(text === lab.initialFiles[check.sameAs]);
    else if (check.sha256Of !== undefined) {
      const other = state.files["/lab/" + check.sha256Of];
      out.push(
        other !== undefined &&
          text.trim() === (await sha256Hex(new TextEncoder().encode(other))),
      );
    } else out.push(false);
  }
  return out;
}

/**
 * Runs one request through the shell. Synchronous: call it in a worker.
 * `stopped` is polled by the shell between statements and inside loops.
 */
export function runShell(
  module: WebAssembly.Module,
  source: string,
  state: ShellState,
  probes: string[] = [],
  stopped: () => boolean = () => false,
): ShellResult {
  if (new TextEncoder().encode(source).length > SOURCE_LIMIT)
    throw new Error("A command can contain up to 16 KiB.");
  const control = new Map<string, File | Directory>([
    [
      "request.json",
      new File(
        new TextEncoder().encode(
          JSON.stringify({ source, state, probes: probes.slice(0, 16) }),
        ),
      ),
    ],
  ]);
  let stderr = "";
  const wasi = new WASI(
    ["gopherforge-shell"],
    ["GOMEMLIMIT=48MiB"],
    [
      new OpenFile(new File([])),
      ConsoleStdout.lineBuffered(() => {}),
      ConsoleStdout.lineBuffered((line) => {
        if (stderr.length < 8192) stderr += line + "\n";
      }),
      new PreopenDirectory("/control", control),
    ],
    { debug: false },
  );
  const instance = new WebAssembly.Instance(module, {
    wasi_snapshot_preview1: wasi.wasiImport,
    gopherforge_shell: { checkpoint: () => (stopped() ? 1 : 0) },
  });
  let code: number;
  try {
    code = wasi.start(instance as unknown as { exports: { memory: WebAssembly.Memory; _start: () => unknown } });
  } catch (e) {
    throw new Error("The lab runtime stopped: " + (e instanceof Error ? e.message : String(e)));
  }
  if (code !== 0) throw new Error(`The lab runtime stopped (${code}). ${stderr.trim()}`);
  const response = control.get("response.json");
  if (!(response instanceof File)) throw new Error("The lab runtime returned nothing.");
  if (response.data.byteLength > 16 * 1024 * 1024) throw new Error("Lab response exceeded its limit.");
  const result = JSON.parse(new TextDecoder().decode(response.data)) as ShellResult;
  result.state.funcs ??= {};
  if (!validState(result.state)) throw new Error("The lab returned a state outside its limits.");
  return result;
}
