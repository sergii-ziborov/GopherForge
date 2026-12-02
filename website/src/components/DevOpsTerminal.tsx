"use client";

import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import catalog from "@/content/devops-labs.json";
import {
  gradeLab,
  initialState,
  probesOf,
  resolvePath,
  validState,
  writeFile,
  type Lab,
  type ShellResult,
  type ShellState,
} from "@/lib/devops-shell";

const SANDBOX: Lab = {
  id: "sandbox",
  title: "Free terminal",
  objective: "A Linux-style shell with a simulated Kubernetes cluster, Docker, Git, Helm and systemd.",
  instructions:
    "Try help, ls and cat. Run kind create cluster to start a simulated cluster, then kubectl get nodes, kubectl create deployment web --image=gopherforge/web:v1, docker run, git init or helm install. Everything is simulated in this tab: nothing reaches a real cluster or the network.",
  initialFiles: { "README.txt": "Your files live under /lab and stay in this browser.\nRun help for the commands.\n" },
  starter: "",
  checks: [],
  group: "sandbox",
};
const LABS: Lab[] = [SANDBOX, ...(catalog.labs as Lab[])];
const GROUPS: [Lab["group"], string][] = [
  ["sandbox", "Sandbox"],
  ["kubernetes", "Kubernetes labs"],
  ["devops", "DevOps labs"],
];
const EDITORS = new Set(["nano", "vi", "vim", "edit", "code", "pico", "emacs", "open"]);
const COMMANDS = [
  "awk", "base64", "basename", "cat", "cd", "chmod", "clear", "cluster", "cp", "curl", "cut", "date", "diff",
  "dirname", "docker", "echo", "env", "export", "find", "git", "grep", "head", "helm", "help", "history",
  "journalctl", "kill", "kind", "kubectl", "ls", "lsof", "minikube", "mkdir", "mv", "nano", "printf", "ps",
  "pwd", "rm", "rmdir", "sed", "seq", "sha256sum", "sleep", "sort", "systemctl", "tail", "tee", "touch",
  "traffic", "tree", "tr", "uniq", "wc", "wget", "xargs", "yq", "jq",
];
const MAX_ENTRIES = 400;
const TIMEOUT_MS = 30_000;

type Entry = { id: number; kind: "command" | "output" | "error" | "notice"; text: string; prompt?: string; status?: number };
type Saved = { state: ShellState; history: string[]; ready: boolean };

let nextID = 1;
const storageKey = (id: string) => "gopherforge.terminal.v1." + id;
const promptOf = (cwd: string) => "lab:" + (cwd === "/lab" ? "~" : cwd.startsWith("/lab/") ? "~" + cwd.slice(4) : cwd) + "$ ";
// Escape sequences other than clear are not rendered.
const plain = (text: string) => text.replace(/\x1b\[[0-9;?]*[A-Za-z]/g, "");

function load(lab: Lab): Saved | null {
  try {
    const raw = localStorage.getItem(storageKey(lab.id));
    if (!raw) return null;
    const saved = JSON.parse(raw) as Saved;
    return validState(saved.state) ? saved : null;
  } catch {
    return null;
  }
}

/** Runs prompts in a worker that is replaced when a prompt is stopped. */
function useShell() {
  const worker = useRef<Worker | null>(null);
  const pending = useRef<{ id: number; resolve: (r: ShellResult) => void; reject: (e: Error) => void; timer: number } | null>(null);
  const [stage, setStage] = useState("");
  const spawn = useCallback(() => {
    const w = new Worker(new URL("../workers/devops.worker.ts", import.meta.url), { type: "module" });
    w.onmessage = (event: MessageEvent) => {
      const data = event.data;
      if (data.type === "stage") return setStage(data.label);
      const job = pending.current;
      if (!job || job.id !== data.id) return;
      clearTimeout(job.timer);
      pending.current = null;
      setStage("");
      if (data.type === "result") job.resolve(data.result);
      else job.reject(new Error(data.message));
    };
    worker.current = w;
    return w;
  }, []);
  const stop = useCallback((reason: string) => {
    worker.current?.terminate();
    worker.current = null;
    const job = pending.current;
    pending.current = null;
    setStage("");
    if (job) {
      clearTimeout(job.timer);
      job.reject(new Error(reason));
    }
  }, []);
  const run = useCallback(
    (source: string, state: ShellState, probes: string[]) =>
      new Promise<ShellResult>((resolve, reject) => {
        const w = worker.current ?? spawn();
        const id = nextID++;
        const timer = window.setTimeout(() => stop("Stopped after 30 seconds. The lab is as it was before this command."), TIMEOUT_MS);
        pending.current = { id, resolve, reject, timer };
        w.postMessage({ id, source, state, probes });
      }),
    [spawn, stop],
  );
  useEffect(() => () => worker.current?.terminate(), []);
  return { run, stop, stage };
}

/** Puts the caret back on the command line. On a touch screen that would
 * bring up the keyboard and zoom the page unasked, so there only a tap on the
 * terminal does it, or a command run from the keyboard keeps it. */
function settle(input: HTMLInputElement | null) {
  if (!input) return;
  if (document.activeElement === input || window.matchMedia("(pointer: fine)").matches) input.focus({ preventScroll: true });
}

export default function DevOpsTerminal() {
  const [lab, setLab] = useState<Lab>(SANDBOX);
  const [state, setState] = useState<ShellState>(() => initialState(SANDBOX.initialFiles));
  const [entries, setEntries] = useState<Entry[]>([]);
  const [history, setHistory] = useState<string[]>([]);
  const [input, setInput] = useState("");
  const [continuation, setContinuation] = useState<string | null>(null);
  const [running, setRunning] = useState(false);
  const [probes, setProbes] = useState<string[] | undefined>(undefined);
  const [grades, setGrades] = useState<boolean[]>([]);
  const [editor, setEditor] = useState<{ path: string; text: string } | null>(null);
  const [notice, setNotice] = useState("");
  const shell = useShell();
  const cursor = useRef<number | null>(null);
  const scroller = useRef<HTMLDivElement>(null);
  const inputRef = useRef<HTMLInputElement>(null);
  const stateRef = useRef(state);
  stateRef.current = state;
  // Bumped on every open, so a lab's setup that finishes late is ignored.
  const opened = useRef(0);

  const append = useCallback((items: Omit<Entry, "id">[]) => {
    setEntries((old) => {
      let next = old;
      for (const item of items) {
        if (item.kind !== "command" && item.text.includes("\x1b[2J")) {
          next = [];
          item.text = item.text.slice(item.text.lastIndexOf("\x1b[2J") + 4);
        }
        const text = plain(item.text);
        if (item.kind !== "command" && !text) continue;
        next = [...next, { ...item, text: text.length > 65_536 ? text.slice(0, 65_536) + "\n… output clipped" : text, id: nextID++ }];
      }
      return next.slice(-MAX_ENTRIES);
    });
  }, []);

  const persist = useCallback((labID: string, saved: Saved) => {
    try {
      localStorage.setItem(storageKey(labID), JSON.stringify(saved));
    } catch {
      setNotice("Browser storage is full or unavailable: this lab lasts for this tab only.");
    }
  }, []);

  // Opens a lab: the saved state, or a fresh one with its setup run unseen.
  const open = useCallback(
    async (next: Lab, fresh = false) => {
      shell.stop("");
      const token = ++opened.current;
      setLab(next);
      setEntries([]);
      setContinuation(null);
      setEditor(null);
      setNotice("");
      setProbes(undefined);
      const saved = fresh ? null : load(next);
      let current = saved?.state ?? initialState(next.initialFiles);
      setHistory(saved?.history ?? []);
      setState(current);
      const checks = probesOf(next);
      if ((!saved?.ready && next.setup) || checks.length) {
        setRunning(true);
        try {
          if (!saved?.ready && next.setup) {
            const r = await shell.run(next.setup, current, []);
            current = r.state;
          }
          const r = checks.length ? await shell.run(":", current, checks) : null;
          if (token !== opened.current) return;
          setState(current);
          setProbes(r?.probes);
          persist(next.id, { state: current, history: saved?.history ?? [], ready: true });
        } catch (e) {
          if (token !== opened.current) return;
          if (e instanceof Error && e.message) append([{ kind: "error", text: e.message }]);
        } finally {
          if (token === opened.current) setRunning(false);
        }
      }
      if (token !== opened.current) return;
      setRunning(false);
      append([{ kind: "notice", text: next.id === "sandbox" ? "Simulated terminal. Type help, or kind create cluster to start Kubernetes." : next.title + ": " + next.objective }]);
      settle(inputRef.current);
    },
    [append, persist, shell],
  );

  useEffect(() => {
    const wanted = new URLSearchParams(window.location.search).get("lab");
    const found = LABS.find((l) => l.id === wanted || l.id === "k8s-" + wanted);
    void open(found ?? SANDBOX);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  useEffect(() => {
    let live = true;
    void gradeLab(lab, state, probes).then((g) => live && setGrades(g));
    return () => {
      live = false;
    };
  }, [lab, state, probes]);

  useEffect(() => {
    scroller.current?.scrollTo({ top: scroller.current.scrollHeight });
  }, [entries, running]);

  const execute = useCallback(
    async (line: string) => {
      const prompt = continuation === null ? promptOf(stateRef.current.cwd) : "> ";
      append([{ kind: "command", text: line, prompt }]);
      const source = continuation === null ? line : continuation + "\n" + line;
      const trimmed = source.trim();
      if (continuation === null) {
        if (!trimmed) return;
        const words = trimmed.split(/\s+/);
        if (trimmed === "clear" || trimmed === "reset") {
          setEntries([]);
          if (trimmed === "reset") void open(lab, true);
          return;
        }
        if (trimmed === "history") {
          append([{ kind: "output", text: history.map((h, i) => `${String(i + 1).padStart(4)}  ${h}`).join("\n") + "\n" }]);
          return;
        }
        if (EDITORS.has(words[0]) && words.length === 2 && !/[|;&<>$`]/.test(trimmed)) {
          const path = resolvePath(stateRef.current.cwd, words[1]);
          if (stateRef.current.dirs[path]) {
            append([{ kind: "error", text: `${words[0]}: ${words[1]}: is a directory\n` }]);
            return;
          }
          setEditor({ path, text: stateRef.current.files[path] ?? "" });
          return;
        }
      }
      setHistory((h) => [...h.filter((x) => x !== trimmed), trimmed].slice(-200));
      setRunning(true);
      try {
        const r = await shell.run(source, stateRef.current, probesOf(lab));
        if (r.incomplete) {
          setContinuation(source);
          return;
        }
        setContinuation(null);
        const chunks = r.output ?? [
          { text: r.stdout, error: false },
          { text: r.stderr, error: true },
        ];
        append(chunks.map((c) => ({ kind: c.error ? "error" : "output", text: c.text })));
        setEntries((old) => {
          const index = old.findLastIndex((e) => e.kind === "command");
          if (index < 0) return old;
          const copy = old.slice();
          copy[index] = { ...copy[index], status: r.status };
          return copy;
        });
        setState(r.state);
        setProbes(r.probes);
        persist(lab.id, { state: r.state, history: [...history.filter((x) => x !== trimmed), trimmed].slice(-200), ready: true });
      } catch (e) {
        setContinuation(null);
        if (e instanceof Error && e.message) append([{ kind: "error", text: e.message + "\n" }]);
      } finally {
        setRunning(false);
        settle(inputRef.current);
      }
    },
    [append, continuation, history, lab, open, persist, shell],
  );

  const complete = () => {
    const before = input;
    const match = before.match(/(\S*)$/)!;
    const word = match[1];
    const first = !before.slice(0, before.length - word.length).trim();
    let options: string[];
    if (first && !word.includes("/")) options = COMMANDS.filter((c) => c.startsWith(word));
    else {
      const slash = word.lastIndexOf("/");
      const dir = resolvePath(state.cwd, slash >= 0 ? word.slice(0, slash + 1) || "/" : ".");
      const prefix = word.slice(slash + 1);
      const names = new Set<string>();
      for (const p of [...Object.keys(state.files), ...Object.keys(state.dirs)]) {
        if (p.startsWith(dir === "/" ? "/" : dir + "/") && p !== dir) {
          const rest = p.slice(dir === "/" ? 1 : dir.length + 1);
          const name = rest.split("/")[0];
          if (name.startsWith(prefix)) names.add(name + (rest.includes("/") || state.dirs[p] ? "/" : ""));
        }
      }
      options = [...names].map((n) => word.slice(0, slash + 1) + n);
    }
    if (options.length === 1) setInput(before.slice(0, before.length - word.length) + options[0] + (options[0].endsWith("/") ? "" : " "));
    else if (options.length > 1) {
      let common = options[0];
      for (const o of options) while (!o.startsWith(common)) common = common.slice(0, -1);
      if (common.length > word.length) setInput(before.slice(0, before.length - word.length) + common);
      else append([{ kind: "command", text: before, prompt: promptOf(state.cwd) }, { kind: "output", text: options.join("  ") + "\n" }]);
    }
  };

  const onKey = (e: React.KeyboardEvent<HTMLInputElement>) => {
    if (e.key === "Enter") {
      e.preventDefault();
      if (running) return;
      const line = input;
      setInput("");
      cursor.current = null;
      void execute(line);
    } else if (e.key === "ArrowUp" || e.key === "ArrowDown") {
      if (!history.length) return;
      e.preventDefault();
      const at = cursor.current ?? history.length;
      const next = Math.max(0, Math.min(history.length, at + (e.key === "ArrowUp" ? -1 : 1)));
      cursor.current = next;
      setInput(next === history.length ? "" : history[next]);
    } else if (e.key === "Tab") {
      e.preventDefault();
      complete();
    } else if (e.key === "c" && e.ctrlKey) {
      e.preventDefault();
      if (running) shell.stop("^C — stopped. The lab is as it was before this command.");
      else {
        append([{ kind: "command", text: input + "^C", prompt: continuation === null ? promptOf(state.cwd) : "> " }]);
        setInput("");
        setContinuation(null);
      }
    } else if (e.key === "l" && e.ctrlKey) {
      e.preventDefault();
      setEntries([]);
    }
  };

  // Pasted lines run as one script, as in a real terminal.
  const onPaste = (e: React.ClipboardEvent<HTMLInputElement>) => {
    const text = e.clipboardData.getData("text");
    if (!text.includes("\n") || running) return;
    e.preventDefault();
    setInput("");
    void execute((input + text).replace(/\n+$/, ""));
  };

  const saveEditor = () => {
    if (!editor) return;
    try {
      const next = writeFile(state, editor.path, editor.text);
      setState(next);
      persist(lab.id, { state: next, history, ready: true });
      append([{ kind: "notice", text: `Saved ${editor.path.replace(/^\/lab\//, "")} (${new TextEncoder().encode(editor.text).length} bytes).` }]);
      setEditor(null);
      if (probesOf(lab).length) {
        // Command checks look at the lab again with the saved file.
        setRunning(true);
        shell
          .run(":", next, probesOf(lab))
          .then((r) => {
            setState(r.state);
            setProbes(r.probes);
          })
          .catch(() => {})
          .finally(() => setRunning(false));
      }
      settle(inputRef.current);
    } catch (e) {
      setNotice(e instanceof Error ? e.message : String(e));
    }
  };

  const passed = grades.filter(Boolean).length;
  const files = useMemo(() => Object.keys(state.files).sort(), [state.files]);

  return (
    <div className="term">
      <aside className="term-side" aria-label="Labs">
        {GROUPS.map(([group, title]) => (
          <section key={group}>
            <h2>{title}</h2>
            <ul>
              {LABS.filter((l) => l.group === group).map((l) => (
                <li key={l.id}>
                  <button type="button" className={l.id === lab.id ? "active" : ""} aria-current={l.id === lab.id} onClick={() => void open(l)}>
                    {l.title}
                  </button>
                </li>
              ))}
            </ul>
          </section>
        ))}
      </aside>
      <div className="term-main">
        <header className="term-lab">
          <div>
            <p className="eyebrow">{lab.group === "sandbox" ? "SANDBOX" : lab.group === "kubernetes" ? "KUBERNETES LAB" : "DEVOPS LAB"}</p>
            <h2>{lab.title}</h2>
            <p>{lab.objective}</p>
          </div>
          <details open={lab.group !== "sandbox"}>
            <summary>Instructions</summary>
            <p>{lab.instructions}</p>
            {lab.starter && (
              <button type="button" disabled={running} onClick={() => void execute(lab.starter.replace(/\n+$/, ""))}>
                Run the starter script
              </button>
            )}
          </details>
          {lab.checks.length > 0 && (
            <div className="term-checks" aria-live="polite">
              <p>
                <strong>
                  {passed} of {lab.checks.length} checks pass
                </strong>
                {passed === lab.checks.length ? " · lab complete" : ""}
              </p>
              <ul>
                {lab.checks.map((c, i) => (
                  <li key={i} className={grades[i] ? "ok" : ""}>
                    <span aria-hidden="true">{grades[i] ? "✓" : "○"}</span> {c.description}
                  </li>
                ))}
              </ul>
            </div>
          )}
          <div className="term-actions">
            <button type="button" onClick={() => void open(lab, true)}>
              Reset lab
            </button>
            {files.length > 0 && (
              <select aria-label="Open a file in the editor" value="" onChange={(e) => e.target.value && setEditor({ path: e.target.value, text: state.files[e.target.value] })}>
                <option value="">Edit a file…</option>
                {files.map((f) => (
                  <option key={f} value={f}>
                    {f.replace(/^\/lab\//, "")}
                  </option>
                ))}
              </select>
            )}
          </div>
          {notice && <p className="term-notice">{notice}</p>}
        </header>
        <div className="term-screen" ref={scroller} onClick={() => window.getSelection()?.isCollapsed && inputRef.current?.focus()}>
          {entries.map((e) =>
            e.kind === "command" ? (
              <div key={e.id} className="term-line">
                <span className="term-prompt">{e.prompt}</span>
                {e.text}
                {e.status ? <span className="term-status"> [exit {e.status}]</span> : null}
              </div>
            ) : (
              <pre key={e.id} className={"term-out term-" + e.kind}>
                {e.text}
              </pre>
            ),
          )}
          {running && (
            <p className="term-running">
              <span className="term-spinner" aria-hidden="true" /> {shell.stage || "Running…"} <kbd>Ctrl C</kbd> stops
            </p>
          )}
          {editor ? (
            <div className="term-editor" role="dialog" aria-label={"Edit " + editor.path}>
              <p>
                <strong>{editor.path.replace(/^\/lab\//, "")}</strong> · Ctrl S or Save writes it to /lab
              </p>
              <textarea
                autoFocus
                spellCheck={false}
                value={editor.text}
                onChange={(e) => setEditor({ ...editor, text: e.target.value })}
                onKeyDown={(e) => {
                  if ((e.metaKey || e.ctrlKey) && e.key === "s") {
                    e.preventDefault();
                    saveEditor();
                  } else if (e.key === "Escape") setEditor(null);
                }}
              />
              <div>
                <button type="button" onClick={saveEditor}>
                  Save
                </button>
                <button type="button" onClick={() => setEditor(null)}>
                  Cancel
                </button>
              </div>
            </div>
          ) : (
            <label className="term-input">
              <span className="term-prompt">{continuation === null ? promptOf(state.cwd) : "> "}</span>
              <input
                ref={inputRef}
                value={input}
                onChange={(e) => setInput(e.target.value)}
                onKeyDown={onKey}
                onPaste={onPaste}
                aria-label="Command"
                autoCapitalize="off"
                autoComplete="off"
                autoCorrect="off"
                spellCheck={false}
                enterKeyHint="send"
              />
            </label>
          )}
        </div>
        <p className="term-foot">
          Simulated: commands run in a Go shell compiled to WebAssembly on this device. The cluster, containers and network are a teaching model, not
          real Kubernetes or Docker. Your labs stay in this browser.
        </p>
      </div>
    </div>
  );
}
