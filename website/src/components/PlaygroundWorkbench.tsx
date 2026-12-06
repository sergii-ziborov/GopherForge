"use client";
import { useEffect, useMemo, useRef, useState } from "react";
import dynamic from "next/dynamic";
import { ProjectTree, type CreateKind } from "./ProjectTree";
import { DatabaseView } from "./PlaygroundDatabase";
import FlightReplay, { decodeFlight } from "./FlightReplay";
import { VirtualDeviceBoard } from "./VirtualDeviceBoard";
import {
  PopoverMenu,
  type MenuItem,
  type MenuPlacement,
} from "./PlaygroundMenu";
import {
  CloseIcon,
  DebugIcon,
  FileIcon,
  FormatIcon,
  MoreIcon,
  PlayIcon,
  ShareIcon,
  SidebarIcon,
  StopIcon,
  TestIcon,
} from "./PlaygroundIcons";
import {
  baseName,
  modulePath,
  parentOf,
  starters,
  type StarterKind,
} from "@/lib/playground-files";
import {
  dependencyNote,
  playgroundTemplates,
  templateSections,
} from "@/lib/playground-templates";
import toolchain from "@/lib/go-toolchain.json";
import type { GoMode, GoResult } from "@/lib/go-browser";
import type { useGoBrowser } from "./useGoBrowser";
import type { SecureView } from "./useSecureRoom";
import type { Awareness } from "y-protocols/awareness";
import { nickname, type PeerCursor } from "@/lib/playground-identity";
import companion from "@/content/mcp-package.json";
const mcpSetup = `npm install --global https://gopherforge.app${companion.archive}\ngopherforge-mcp setup`;
const Editor = dynamic(() => import("./GoEditor").then((m) => m.GoEditor), {
  ssr: false,
  loading: () => <p className="pg-editor-loading">Loading the editor…</p>,
});
type Room = {
  id: string;
  role: string;
  revision: number;
  expiresAt: number;
  participants: { name: string; kind: string }[];
  runs: {
    id: string;
    device: string;
    phase: string;
    status: string;
    revision: number;
    stdout: string;
    stderr: string;
  }[];
  requests?: { revision: number }[];
  changes?: {
    id: string;
    name: string;
    revision: number;
    paths: string[];
    kind?: string;
  }[];
};
type Props = {
  title: string;
  virtualDevice: boolean;
  nickname: string;
  identityRequest: { reason: string } | null;
  onIdentity: (name: string) => void;
  onCancelIdentity: () => void;
  onRenameSelf: () => void;
  onSelection: (anchor: number, head: number) => void;
  peerCursors: PeerCursor[];
  connecting: boolean;
  files: Record<string, string>;
  databases: Record<string, Uint8Array>;
  driverInstalled: boolean;
  onDatabaseChange: (path: string, bytes: Uint8Array) => void;
  onAddDriver: () => void;
  onReplaceDatabase: (path: string, file: File) => void;
  folders: string[];
  active: string;
  onOpen: (path: string, line?: number) => void;
  readOnly: boolean;
  documentKey: string;
  revealLine: number;
  compiler: ReturnType<typeof useGoBrowser>;
  breakpoints: Record<string, number[]>;
  onBreakpoint: (file: string, line: number) => void;
  onClearBreakpoints: () => void;
  onRun: (mode: GoMode) => void;
  result: (GoResult & { source: string; mode: GoMode }) | null;
  onDownloadCSV: (name: string, text: string) => void;
  onSaveCSV: (name: string, text: string) => void;
  sourceHash: string;
  stdin: string;
  onStdin: (v: string) => void;
  onEdit: (v: string) => void;
  onMessage: (v: string) => void;
  onExport: () => void;
  onImport: (file: File) => void;
  /** A starter key or a template id. */
  onNewProject: (kind: string) => void;
  onCreate: (kind: CreateKind, parent: string, name: string) => string | null;
  onRename: (path: string, name: string) => string | null;
  onDelete: (path: string) => void;
  onDuplicate: (path: string) => void;
  onDownload: (path: string) => void;
  onMove: (from: string, folder: string) => void;
  message: string;
  room: Room | null;
  secure: SecureView | null;
  awareness?: Awareness;
  links: Partial<Record<"owner" | "edit" | "view", string>>;
  connected: boolean;
  conflict: boolean;
  onLoadLatest: () => void;
  onPublish: () => void;
  onCreateRoom: (encrypted: boolean) => void;
  onJoin: (link: string) => void;
  onLeave: () => void;
  onClose: () => void;
  onRestore: (id: string) => void;
  confirmation: { message: string; action: () => void } | null;
  onDismissConfirmation: () => void;
  prepared: GoResult["prepared"] | null;
  preparedStale: boolean;
};
type DockTab = "output" | "input" | "problems" | "debug" | "packages";
const modeNames: Record<GoMode, string> = {
  run: "Run",
  test: "Tests",
  check: "Check",
  format: "Format",
  build: "Build",
  debug: "Debug",
  packages: "Packages",
} as Record<GoMode, string>;
const empty: number[] = [];

/** A native <dialog>: focus stays inside, Escape and the backdrop dismiss it. */
function Modal({
  label,
  onClose,
  children,
}: {
  label: string;
  onClose: () => void;
  children: React.ReactNode;
}) {
  const ref = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    const dialog = ref.current;
    if (dialog && !dialog.open) dialog.showModal();
    return () => dialog?.close();
  }, []);
  return (
    <dialog
      ref={ref}
      className="pg-modal"
      aria-label={label}
      onCancel={(e) => {
        e.preventDefault();
        onClose();
      }}
      onClick={(e) => {
        if (e.target === e.currentTarget) onClose();
      }}
    >
      <div className="pg-modal-body">{children}</div>
    </dialog>
  );
}

export function PlaygroundWorkbench(p: Props) {
  const [tab, setTab] = useState<DockTab>("output"),
    [filesVisible, setFilesVisible] = useState(true),
    [shareOpen, setShareOpen] = useState(false),
    [compact, setCompact] = useState(false),
    [mac, setMac] = useState(true),
    [fontSize, setFontSize] = useState(14),
    [wrap, setWrap] = useState(false),
    [search, setSearch] = useState(0),
    [encrypted, setEncrypted] = useState(true),
    [joinLink, setJoinLink] = useState(""),
    [dockHeight, setDockHeight] = useState(230),
    [frame, setFrame] = useState(0),
    [copied, setCopied] = useState(""),
    [tabs, setTabs] = useState<string[]>([p.active]),
    [caret, setCaret] = useState(0),
    [more, setMore] = useState<MenuPlacement | null>(null),
    [newProject, setNewProject] = useState<string | null>(null),
    [pendingDelete, setPendingDelete] = useState<string | null>(null),
    [identityName, setIdentityName] = useState(""),
    [identityError, setIdentityError] = useState(""),
    [header, setHeader] = useState(97);
  const upload = useRef<HTMLInputElement>(null),
    moreButton = useRef<HTMLButtonElement>(null),
    drag = useRef<number | null>(null);

  useEffect(() => {
    const query = window.matchMedia("(max-width: 760px)");
    const apply = () => {
      setCompact(query.matches);
      if (query.matches) setFilesVisible(false);
    };
    apply();
    query.addEventListener("change", apply);
    setMac(/Mac|iPhone|iPad/.test(navigator.platform || navigator.userAgent));
    return () => query.removeEventListener("change", apply);
  }, []);
  useEffect(() => {
    const el = document.querySelector(".site-header");
    if (!el) return;
    const measure = () => setHeader(el.getBoundingClientRect().height);
    const observer = new ResizeObserver(measure);
    observer.observe(el);
    measure();
    return () => observer.disconnect();
  }, []);
  useEffect(() => {
    try {
      const v = JSON.parse(
        localStorage.getItem("gopherforge.editor.preferences.v1") ?? "null",
      );
      if (v) {
        setFontSize(Math.min(22, Math.max(11, Number(v.fontSize) || 14)));
        setWrap(v.wrap === true);
      }
    } catch {}
  }, []);
  function preference(size: number, wrapping: boolean) {
    setFontSize(size);
    setWrap(wrapping);
    try {
      localStorage.setItem(
        "gopherforge.editor.preferences.v1",
        JSON.stringify({ fontSize: size, wrap: wrapping }),
      );
    } catch {}
  }
  // Open files stay as tabs; a deleted or renamed file's tab goes with it.
  useEffect(() => {
    const exists = (path: string) =>
      Object.hasOwn(p.files, path) || Object.hasOwn(p.databases, path);
    setTabs((old) => {
      const kept = old.filter(exists);
      if (exists(p.active) && !kept.includes(p.active)) kept.push(p.active);
      if (!kept.length) kept.push("main.go");
      return kept.length === old.length && kept.every((t, i) => t === old[i])
        ? old
        : kept;
    });
  }, [p.files, p.databases, p.active]);
  useEffect(() => setCaret(0), [p.active]);
  useEffect(() => {
    if (p.identityRequest) {
      setIdentityName(p.nickname);
      setIdentityError("");
    }
  }, [p.identityRequest, p.nickname]);
  useEffect(() => {
    if (p.compiler.pause) {
      setTab("debug");
      setFrame(0);
      p.onOpen(p.compiler.pause.point.file, p.compiler.pause.point.line);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [p.compiler.pause]);
  useEffect(() => {
    if (p.compiler.running && !p.compiler.debugging)
      setTab(
        p.compiler.stage.startsWith("Preparing public") ||
          p.compiler.stage.startsWith("Authenticating")
          ? "packages"
          : "output",
      );
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [p.compiler.running]);
  useEffect(() => {
    if (!p.message) return;
    const timer = setTimeout(() => p.onMessage(""), 9000);
    return () => clearTimeout(timer);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [p.message]);

  const flights = useMemo(
    () =>
      Object.entries(p.result?.flights ?? {}).flatMap(([path, bytes]) => {
        const recording = decodeFlight(bytes);
        return recording ? [{ path, recording }] : [];
      }),
    [p.result],
  );
  const resultText = (p.result?.stdout ?? "") + "\n" + (p.result?.stderr ?? ""),
    diagnostics = [
      ...resultText.matchAll(
        /(?:\/work\/)?([a-zA-Z0-9_./-]+\.go):(\d+)(?::\d+)?:? ([^\n]+)/g,
      ),
    ].filter((m) => Object.hasOwn(p.files, m[1]));
  const shared = p.secure ?? p.room,
    role = shared?.role ?? "local",
    running = p.compiler.running,
    locked = p.readOnly || p.compiler.debugging,
    bpCount = Object.values(p.breakpoints).reduce((n, v) => n + v.length, 0),
    currentFrame = p.compiler.pause?.frames[frame],
    secureLinks = p.secure?.links ?? p.links,
    peers = p.secure?.peers ?? [],
    current = p.result?.source === JSON.stringify(p.files),
    modKey = mac ? "⌘" : "Ctrl ";
  const activeDatabase = Object.hasOwn(p.databases, p.active),
    activeText = p.files[p.active] ?? "",
    beforeCaret = activeText.slice(0, Math.min(caret, activeText.length)),
    line = beforeCaret.split("\n").length,
    column = beforeCaret.length - beforeCaret.lastIndexOf("\n");
  const summary = p.result
    ? `${p.result.exitCode === 0 ? "✓" : "✕"} ${modeNames[p.result.mode] ?? "Run"} ${
        p.result.exitCode === 0
          ? p.result.mode === "test"
            ? "passed"
            : "finished"
          : "failed"
      } · ${(p.result.durationMs / 1000).toFixed(2)} s${current ? "" : " · older source"}`
    : "";

  async function copy(value: string, label: string) {
    try {
      await navigator.clipboard.writeText(value);
      setCopied(label);
      setTimeout(() => setCopied(""), 2000);
    } catch {
      p.onMessage("Copy is unavailable. Select the text and copy it manually.");
    }
  }
  function open(path: string, lineNumber?: number) {
    p.onOpen(path, lineNumber);
    if (compact) setFilesVisible(false);
  }
  function closeTab(path: string) {
    const at = tabs.indexOf(path),
      rest = tabs.filter((t) => t !== path);
    if (!rest.length) return;
    setTabs(rest);
    if (path === p.active) p.onOpen(rest[Math.min(at, rest.length - 1)]);
  }
  function resizeDock(delta: number) {
    setDockHeight((v) =>
      Math.max(110, Math.min(window.innerHeight * 0.62, v + delta)),
    );
  }
  const moreItems: MenuItem[] = [
    {
      label: "Check (compile only)",
      onSelect: () => p.onRun("check"),
      disabled: running,
    },
    {
      label: "Build a .wasm file",
      onSelect: () => p.onRun("build"),
      disabled: running,
    },
    "separator",
    {
      label: "New project…",
      onSelect: () => setNewProject("blank"),
      disabled: locked || running,
    },
    {
      label: "Import ZIP or JSON…",
      onSelect: () => upload.current?.click(),
      disabled: locked || running,
    },
    { label: "Export ZIP", onSelect: p.onExport },
    "separator",
    {
      label: "Find in file",
      hint: modKey + "F",
      onSelect: () => setSearch((v) => v + 1),
    },
    {
      label: "Larger text",
      onSelect: () => preference(fontSize + 1, wrap),
      disabled: fontSize >= 22,
    },
    {
      label: "Smaller text",
      onSelect: () => preference(fontSize - 1, wrap),
      disabled: fontSize <= 11,
    },
    {
      label: "Wrap long lines",
      checked: wrap,
      onSelect: () => preference(fontSize, !wrap),
    },
    "separator",
    {
      label: "Playground guide",
      onSelect: () =>
        window.open("/guide#browser-playground", "_blank", "noopener"),
    },
  ];
  const entries = [...Object.keys(p.files), ...Object.keys(p.databases)];
  const deleting = pendingDelete
    ? entries.filter(
        (f) => f === pendingDelete || f.startsWith(pendingDelete + "/"),
      )
    : [];

  return (
    <div
      className="pg"
      style={
        {
          "--pg-header": header + "px",
          "--pg-dock": dockHeight + "px",
        } as React.CSSProperties
      }
      onKeyDown={(e) => {
        const mod = e.metaKey || e.ctrlKey;
        if (mod && e.key === "Enter" && !e.defaultPrevented) {
          e.preventDefault();
          if (!running) p.onRun(e.shiftKey ? "test" : "run");
        } else if (mod && !e.shiftKey && e.key.toLowerCase() === "s") {
          e.preventDefault();
          p.onMessage(
            "Already saved: your draft is kept in this browser as you type.",
          );
        }
      }}
    >
      <header className="pg-bar">
        <div className="pg-bar-start">
          <button
            type="button"
            className="pg-btn pg-btn-icon"
            aria-label={filesVisible ? "Hide files" : "Show files"}
            aria-pressed={filesVisible}
            title={filesVisible ? "Hide files" : "Show files"}
            onClick={() => setFilesVisible((v) => !v)}
          >
            <SidebarIcon />
          </button>
          <div className="pg-title">
            <h1>{p.title}</h1>
            <p>
              <span>{modulePath(p.files)}</span>
              <span>{toolchain.version}</span>
              <span className="pg-title-note">compiled in this browser</span>
            </p>
          </div>
        </div>
        <div className="pg-actions">
          {running ? (
            <button
              type="button"
              className="pg-btn pg-btn-stop"
              onClick={() => p.compiler.stop()}
            >
              <StopIcon />
              <span>Stop</span>
            </button>
          ) : (
            <button
              type="button"
              className="pg-btn pg-btn-primary"
              title={`Run (${modKey}Enter)`}
              onClick={() => p.onRun("run")}
            >
              <PlayIcon />
              <span>Run</span>
              <kbd>{mac ? "⌘↵" : "Ctrl↵"}</kbd>
            </button>
          )}
          <button
            type="button"
            className="pg-btn"
            disabled={running}
            title={`Run go test (${modKey}Shift Enter)`}
            onClick={() => p.onRun("test")}
          >
            <TestIcon />
            <span className="pg-label">Test</span>
          </button>
          <button
            type="button"
            className="pg-btn"
            disabled={running}
            title="Debug: pauses at breakpoints and the first statement"
            onClick={() => {
              setTab("debug");
              p.onRun("debug");
            }}
          >
            <DebugIcon />
            <span className="pg-label">Debug</span>
          </button>
          <button
            type="button"
            className="pg-btn pg-hide-narrow"
            disabled={running || locked}
            title="Format with gofmt"
            onClick={() => p.onRun("format")}
          >
            <FormatIcon />
            <span className="pg-label">Format</span>
          </button>
          <button
            ref={moreButton}
            type="button"
            className="pg-btn pg-btn-icon"
            aria-label="More actions"
            aria-haspopup="menu"
            aria-expanded={!!more}
            onClick={(e) => {
              if (more) {
                setMore(null);
                return;
              }
              const box = e.currentTarget.getBoundingClientRect();
              setMore({ x: box.right, y: box.bottom + 6, align: "end" });
            }}
          >
            <MoreIcon />
          </button>
          <span className="pg-divider" aria-hidden="true" />
          <button
            type="button"
            className={"pg-btn pg-btn-share" + (shared ? " pg-live" : "")}
            aria-expanded={shareOpen}
            aria-controls="pg-share"
            onClick={() => setShareOpen((v) => !v)}
          >
            {shared ? (
              <span className="pg-live-dot" aria-hidden="true" />
            ) : (
              <ShareIcon />
            )}
            <span className="pg-label">{shared ? "Live room" : "Share"}</span>
            {peers.length > 0 && (
              <span className="pg-faces" aria-label={peers.length + " people"}>
                {peers.slice(0, 3).map((peer, i) => (
                  <i
                    key={peer.name + i}
                    style={{ background: peer.color }}
                    title={peer.name}
                  >
                    {peer.name.slice(0, 1).toUpperCase()}
                  </i>
                ))}
              </span>
            )}
          </button>
        </div>
      </header>

      <div
        className={
          "pg-body" +
          (filesVisible ? " pg-with-files" : "") +
          (shareOpen ? " pg-with-share" : "")
        }
      >
        {compact && (filesVisible || shareOpen) && (
          <div
            className="pg-scrim"
            aria-hidden="true"
            onClick={() => {
              setFilesVisible(false);
              setShareOpen(false);
            }}
          />
        )}
        {filesVisible && (
          <aside className="pg-files" aria-label="Project files">
            <ProjectTree
              paths={entries}
              databases={Object.keys(p.databases)}
              folders={p.folders}
              active={p.active}
              readOnly={locked}
              onOpen={(path) => open(path)}
              onCreate={p.onCreate}
              onRename={p.onRename}
              onDelete={(path) => {
                if (entries.some((f) => f.startsWith(path + "/") || f === path))
                  setPendingDelete(path);
                else p.onDelete(path);
              }}
              onDuplicate={p.onDuplicate}
              onDownload={p.onDownload}
              onMove={p.onMove}
              onMessage={p.onMessage}
            />
            <div className="pg-files-foot">
              <span>Saved in this browser</span>
              <button type="button" className="pg-link" onClick={p.onExport}>
                Export ZIP
              </button>
            </div>
          </aside>
        )}

        <section className="pg-code" aria-label="Go workspace">
          <div className="pg-tabs" role="tablist" aria-label="Open files">
            {tabs.map((path) => {
              const same =
                tabs.filter((t) => baseName(t) === baseName(path)).length > 1;
              return (
                <div
                  key={path}
                  className={
                    "pg-tab" + (path === p.active ? " pg-tab-active" : "")
                  }
                >
                  <button
                    type="button"
                    role="tab"
                    aria-selected={path === p.active}
                    title={path}
                    onClick={() => p.onOpen(path)}
                    onAuxClick={(e) => {
                      if (e.button === 1) closeTab(path);
                    }}
                  >
                    <FileIcon
                      path={path}
                      database={Object.hasOwn(p.databases, path)}
                    />
                    <span>{baseName(path)}</span>
                    {same && parentOf(path) && <small>{parentOf(path)}</small>}
                  </button>
                  {tabs.length > 1 && (
                    <button
                      type="button"
                      className="pg-tab-close"
                      aria-label={"Close " + path}
                      onClick={() => closeTab(path)}
                    >
                      <CloseIcon />
                    </button>
                  )}
                </div>
              );
            })}
            {locked && (
              <span className="pg-tabs-badge">
                {p.compiler.debugging
                  ? "Read-only while debugging"
                  : "View only"}
              </span>
            )}
          </div>
          <div className="pg-editor">
            {activeDatabase ? (
              <DatabaseView
                path={p.active}
                bytes={p.databases[p.active]}
                readOnly={locked || running}
                driverInstalled={p.driverInstalled}
                onChange={(bytes) => p.onDatabaseChange(p.active, bytes)}
                onAddDriver={p.onAddDriver}
                onDownload={() => p.onDownload(p.active)}
                onReplace={(file) => p.onReplaceDatabase(p.active, file)}
                onMessage={p.onMessage}
              />
            ) : (
              <Editor
                path={p.active}
                value={activeText}
                readOnly={locked}
                onChange={p.onEdit}
                onRun={() => p.onRun("run")}
                revealLine={p.revealLine}
                breakpoints={p.breakpoints[p.active] ?? empty}
                onBreakpoint={(n) => p.onBreakpoint(p.active, n)}
                debugLine={
                  p.compiler.pause?.point.file === p.active
                    ? p.compiler.pause.point.line
                    : undefined
                }
                documentKey={p.documentKey}
                text={p.secure?.texts.get(p.active)}
                awareness={p.awareness}
                onLimit={() =>
                  p.onMessage(
                    "This edit exceeds the 128 KiB recovery limit. Split the file or import a smaller project.",
                  )
                }
                fontSize={fontSize}
                wrap={wrap}
                searchRequest={search}
                onSelection={(anchor, head) => {
                  setCaret(head);
                  p.onSelection(anchor, head);
                }}
                peerCursors={p.peerCursors}
              />
            )}
          </div>
          <div
            className="pg-resize"
            role="separator"
            aria-label="Resize the results panel"
            aria-orientation="horizontal"
            aria-valuenow={dockHeight}
            tabIndex={0}
            onKeyDown={(e) => {
              if (e.key === "ArrowUp" || e.key === "ArrowDown") {
                e.preventDefault();
                resizeDock(e.key === "ArrowUp" ? 35 : -35);
              }
            }}
            onPointerDown={(e) => {
              drag.current = e.clientY;
              e.currentTarget.setPointerCapture(e.pointerId);
            }}
            onPointerMove={(e) => {
              if (drag.current === null) return;
              const delta = drag.current - e.clientY;
              drag.current = e.clientY;
              resizeDock(delta);
            }}
            onPointerUp={() => {
              drag.current = null;
            }}
          />
          <div className="pg-dock">
            <div className="pg-dock-tabs" role="tablist" aria-label="Results">
              {(
                [
                  ["output", "Output", 0],
                  ["input", "Input", p.stdin ? 1 : 0],
                  ["problems", "Problems", diagnostics.length],
                  ["debug", "Debug", bpCount],
                  ["packages", "Packages", p.prepared?.modules.length ?? 0],
                ] as const
              ).map(([id, label, count]) => (
                <button
                  key={id}
                  type="button"
                  id={"pg-tab-" + id}
                  role="tab"
                  aria-selected={tab === id}
                  aria-controls="pg-panel"
                  onClick={() => setTab(id)}
                >
                  {label}
                  {id !== "input" && count > 0 && (
                    <span
                      className={
                        "pg-count" + (id === "problems" ? " pg-count-warn" : "")
                      }
                    >
                      {count}
                    </span>
                  )}
                  {id === "input" && count > 0 && (
                    <span className="pg-dot" aria-label="has input" />
                  )}
                </button>
              ))}
              <span
                className={
                  "pg-dock-state" +
                  (p.result
                    ? p.result.exitCode === 0
                      ? " pg-ok"
                      : " pg-bad"
                    : "")
                }
                aria-live="polite"
              >
                {running ? "" : summary}
              </span>
            </div>
            <div
              className="pg-dock-content"
              role="tabpanel"
              id="pg-panel"
              aria-labelledby={"pg-tab-" + tab}
            >
              {tab === "output" && (
                <>
                  {running && !p.compiler.debugging && (
                    <p className="pg-running">
                      <span className="pg-spinner" aria-hidden="true" />
                      {p.compiler.stage}
                    </p>
                  )}
                  {!running &&
                    flights.map((f) => (
                      <FlightReplay
                        key={f.path + p.result!.durationMs}
                        name={f.path}
                        recording={f.recording}
                      />
                    ))}
                  {p.virtualDevice && !running && (
                    <VirtualDeviceBoard key={p.result?.durationMs} csv={p.result?.csv?.["virtual-device.csv"]} />
                  )}
                  {!running && Object.entries(p.result?.csv ?? {}).map(([name, text]) => (
                    <div className="pg-shared-result" key={name}>
                      <strong>{name}</strong>{" "}
                      <button className="pg-btn" onClick={() => p.onDownloadCSV(name, text)}>Download CSV</button>{" "}
                      <button className="pg-btn" disabled={locked || Boolean(p.room) || Boolean(p.secure)} onClick={() => p.onSaveCSV(name, text)}>Save to project</button>
                    </div>
                  ))}
                  <pre
                    aria-label="Program output"
                    className={
                      (p.result ? "" : "pg-placeholder") +
                      (running ? " pg-dim" : "")
                    }
                  >
                    {p.result
                      ? resultText.trim() || "(no output)"
                      : `Press Run (${modKey}Enter) or Test. Nothing runs until you do.`}
                  </pre>
                  {p.secure?.runs
                    .slice()
                    .reverse()
                    .map((run) => (
                      <details key={run.id} className="pg-shared-result">
                        <summary>
                          {run.name} · {run.phase} ·{" "}
                          {run.succeeded ? "passed" : "failed"} ·{" "}
                          {run.sourceHash === p.sourceHash
                            ? "current source"
                            : "older source"}
                        </summary>
                        <pre>
                          {run.stdout}
                          {run.stderr && "\n" + run.stderr}
                        </pre>
                      </details>
                    ))}
                  {p.room?.runs
                    .slice()
                    .reverse()
                    .map((run) => (
                      <details key={run.id} className="pg-shared-result">
                        <summary>
                          {run.device} · {run.phase} · {run.status} · revision{" "}
                          {run.revision}
                          {run.revision !== p.room!.revision
                            ? " (older source)"
                            : ""}
                        </summary>
                        <pre>
                          {run.stdout}
                          {run.stderr && "\n" + run.stderr}
                        </pre>
                      </details>
                    ))}
                  {p.room?.requests?.some(
                    (r) => r.revision === p.room!.revision,
                  ) && (
                    <p className="pg-note">
                      A collaborator asked for a run. Read the source, then
                      press Run or Test.
                    </p>
                  )}
                </>
              )}
              {tab === "input" && (
                <label className="pg-input">
                  <span>Standard input</span>
                  <textarea
                    value={p.stdin}
                    onChange={(e) => p.onStdin(e.target.value)}
                    maxLength={65536}
                    spellCheck={false}
                    placeholder={
                      "Lines for fmt.Scan or bufio.Scanner, for example:\nGopher"
                    }
                  />
                  <small>
                    Given to the program when Run starts, followed by end of
                    input. Never uploaded to a room.
                  </small>
                </label>
              )}
              {tab === "problems" &&
                (diagnostics.length ? (
                  <ul className="pg-problems">
                    {diagnostics.map((m, i) => (
                      <li key={i}>
                        <button
                          type="button"
                          onClick={() => p.onOpen(m[1], Number(m[2]))}
                        >
                          <span>
                            {m[1]}:{m[2]}
                          </span>
                          {m[3]}
                        </button>
                      </li>
                    ))}
                  </ul>
                ) : (
                  <p className="pg-quiet">
                    No problems in the last result. Check compiles without
                    running.
                  </p>
                ))}
              {tab === "debug" && (
                <div className="pg-debug">
                  <div className="pg-debug-controls">
                    {p.compiler.pause ? (
                      <>
                        <button
                          type="button"
                          className="pg-chip pg-chip-strong"
                          onClick={() => p.compiler.command("continue")}
                        >
                          Continue
                        </button>
                        <button
                          type="button"
                          className="pg-chip"
                          onClick={() => p.compiler.command("over")}
                        >
                          Step over
                        </button>
                        <button
                          type="button"
                          className="pg-chip"
                          onClick={() => p.compiler.command("into")}
                        >
                          Step into
                        </button>
                        <button
                          type="button"
                          className="pg-chip"
                          onClick={() => p.compiler.command("out")}
                        >
                          Step out
                        </button>
                      </>
                    ) : p.compiler.debugging ? (
                      <button
                        type="button"
                        className="pg-chip"
                        onClick={p.compiler.requestPause}
                      >
                        Pause
                      </button>
                    ) : (
                      <button
                        type="button"
                        className="pg-chip pg-chip-strong"
                        disabled={running}
                        onClick={() => p.onRun("debug")}
                      >
                        Start debugging
                      </button>
                    )}
                    {p.compiler.debugging && (
                      <button
                        type="button"
                        className="pg-chip"
                        onClick={() => p.compiler.stop()}
                      >
                        Stop
                      </button>
                    )}
                    <span className="pg-debug-where">
                      {p.compiler.pause
                        ? `${p.compiler.pause.reason} · ${p.compiler.pause.point.file}:${p.compiler.pause.point.line} · goroutine ${p.compiler.pause.goroutine}`
                        : p.compiler.debugging
                          ? "Running the debug snapshot…"
                          : "Click left of a line number to add a breakpoint."}
                    </span>
                  </div>
                  <div className="pg-debug-columns">
                    <section>
                      <h3>Call stack</h3>
                      {p.compiler.pause?.frames.map((f, i) => (
                        <button
                          type="button"
                          className={
                            "pg-frame" + (frame === i ? " pg-frame-on" : "")
                          }
                          key={f.id + ":" + i}
                          onClick={() => {
                            setFrame(i);
                            p.onOpen(f.file, f.line);
                          }}
                        >
                          {f.function}
                          <small>
                            {f.file}:{f.line}
                          </small>
                        </button>
                      ))}
                      {!p.compiler.pause && (
                        <p className="pg-quiet">Nothing paused.</p>
                      )}
                    </section>
                    <section>
                      <h3>
                        Locals
                        {currentFrame ? " · " + currentFrame.function : ""}
                      </h3>
                      {p.compiler.pause && frame === 0 ? (
                        <table className="pg-locals">
                          <tbody>
                            {Object.entries(p.compiler.pause.locals).map(
                              ([key, value]) => (
                                <tr key={key}>
                                  <th scope="row">{key}</th>
                                  <td>{value}</td>
                                </tr>
                              ),
                            )}
                          </tbody>
                        </table>
                      ) : (
                        <p className="pg-quiet">
                          {frame > 0
                            ? "Only the current frame's values are captured."
                            : "Pause to see the current frame's values."}
                        </p>
                      )}
                    </section>
                    <section>
                      <h3>Breakpoints</h3>
                      {Object.entries(p.breakpoints).flatMap(([file, lines]) =>
                        lines.map((n) => (
                          <button
                            type="button"
                            className="pg-breakpoint"
                            key={file + n}
                            disabled={p.compiler.debugging}
                            onClick={() => p.onOpen(file, n)}
                          >
                            <i aria-hidden="true" />
                            {file}:{n}
                          </button>
                        )),
                      )}
                      {bpCount ? (
                        <button
                          type="button"
                          className="pg-link"
                          disabled={p.compiler.debugging}
                          onClick={p.onClearBreakpoints}
                        >
                          Remove all
                        </button>
                      ) : (
                        <p className="pg-quiet">None yet.</p>
                      )}
                    </section>
                  </div>
                  <p className="pg-quiet">
                    Project source only. Values are bounded; no watches or
                    edits. Paused time does not count toward the 30-second run
                    limit.
                  </p>
                </div>
              )}
              {tab === "packages" && (
                <div className="pg-packages">
                  <div className="pg-row">
                    <p>
                      Reads the exact requirements in{" "}
                      <button
                        type="button"
                        className="pg-link"
                        onClick={() => p.onOpen("go.mod")}
                      >
                        go.mod
                      </button>
                      , downloads them from proxy.golang.org and checks go.sum
                      and the Go checksum database. Your own code is not sent
                      anywhere.
                    </p>
                    <button
                      type="button"
                      className="pg-chip pg-chip-strong"
                      disabled={running || locked}
                      onClick={() => p.onRun("packages")}
                    >
                      Prepare packages
                    </button>
                  </div>
                  {p.preparedStale && (
                    <p className="pg-note">
                      go.mod changed. Prepare again before you use these
                      packages.
                    </p>
                  )}
                  {p.prepared?.modules.map((m) => (
                    <div className="pg-package" key={m.path}>
                      <strong>{m.path}</strong>
                      <span>{m.version}</span>
                      <small>✓ {m.checksum}</small>
                    </div>
                  ))}
                  {!p.prepared && (
                    <p className="pg-quiet">
                      Nothing prepared in this session. Packages verified
                      earlier are restored when Run starts.
                    </p>
                  )}
                  <p className="pg-quiet">
                    Up to 24 modules, 512 files and 8 MiB of source. Pure Go
                    only: no cgo, assembly or network access from your program.
                    Run never installs packages.
                  </p>
                </div>
              )}
            </div>
          </div>
          <footer className="pg-status">
            <span
              className={
                "pg-status-mode" +
                (running ? " pg-busy" : shared ? " pg-shared" : "")
              }
            >
              <i aria-hidden="true" />
              {p.compiler.pause ? (
                "Paused"
              ) : running ? (
                p.compiler.stage
              ) : shared ? (
                `${p.secure ? "Encrypted room" : "App / MCP room"} · ${role} · until ${new Date(
                  shared.expiresAt,
                ).toLocaleTimeString([], {
                  hour: "2-digit",
                  minute: "2-digit",
                })}`
              ) : (
                <>
                  Local draft
                  <span className="pg-hide-narrow">
                    · nothing is uploaded until you share
                  </span>
                </>
              )}
            </span>
            <span className="pg-status-end">
              {activeDatabase ? (
                <span>
                  SQLite · {(p.databases[p.active].length / 1024).toFixed(1)}{" "}
                  KiB
                </span>
              ) : (
                <>
                  <span>
                    Ln {line}, Col {column}
                  </span>
                  <span>{p.active.endsWith(".go") ? "Go" : "Text"}</span>
                </>
              )}
              <span className="pg-hide-narrow">{toolchain.version}</span>
            </span>
          </footer>
        </section>

        {shareOpen && (
          <aside
            id="pg-share"
            className="pg-share"
            aria-label="Share and collaborate"
          >
            <div className="pg-share-head">
              <h2>
                {p.secure
                  ? "Encrypted live room"
                  : p.room
                    ? "App / MCP room"
                    : "Code together"}
              </h2>
              <button
                type="button"
                className="pg-btn pg-btn-icon pg-btn-ghost"
                aria-label="Close the share panel"
                onClick={() => setShareOpen(false)}
              >
                <CloseIcon />
              </button>
            </div>
            {!shared ? (
              <>
                <p>
                  Open a one-hour room and send its link. Everyone edits the
                  same files with named cursors. Run and Test still need each
                  person&apos;s own button press.
                </p>
                <fieldset className="pg-choices">
                  <legend>Room type</legend>
                  <label
                    className={"pg-choice" + (encrypted ? " pg-choice-on" : "")}
                  >
                    <input
                      type="radio"
                      name="pg-room"
                      checked={encrypted}
                      onChange={() => setEncrypted(true)}
                    />
                    <span>
                      <strong>Encrypted</strong>
                      <small>
                        End-to-end encrypted with live merging and change
                        history. The key stays in the link. GopherForge 1.3.3
                        and later, and the JavaScript MCP companion.
                      </small>
                    </span>
                  </label>
                  <label
                    className={
                      "pg-choice" + (!encrypted ? " pg-choice-on" : "")
                    }
                  >
                    <input
                      type="radio"
                      name="pg-room"
                      checked={!encrypted}
                      onChange={() => setEncrypted(false)}
                    />
                    <span>
                      <strong>Compatible</strong>
                      <small>
                        For GopherForge 1.3.2 and remote MCP clients. The relay
                        can read the source and output.
                      </small>
                    </span>
                  </label>
                </fieldset>
                <button
                  type="button"
                  className="pg-btn pg-btn-primary pg-wide"
                  disabled={running || p.connecting}
                  onClick={() => p.onCreateRoom(encrypted)}
                >
                  Create a one-hour room
                </button>
                <form
                  className="pg-join"
                  onSubmit={(e) => {
                    e.preventDefault();
                    p.onJoin(joinLink);
                  }}
                >
                  <label htmlFor="pg-join-link">Or join with a link</label>
                  <div>
                    <input
                      id="pg-join-link"
                      value={joinLink}
                      onChange={(e) => setJoinLink(e.target.value)}
                      placeholder="https://gopherforge.app/playground#…"
                    />
                    <button
                      type="submit"
                      className="pg-btn"
                      disabled={!joinLink || running || p.connecting}
                    >
                      Join
                    </button>
                  </div>
                </form>
              </>
            ) : (
              <>
                <p
                  className={
                    "pg-pill" +
                    (p.secure?.connected || p.connected ? "" : " pg-pill-off")
                  }
                >
                  {p.secure?.connected || p.connected
                    ? "Connected"
                    : "Offline · your draft is kept"}{" "}
                  · {role}
                </p>
                <div className="pg-people">
                  <h3>People</h3>
                  <p>
                    <strong>{p.nickname || "You"}</strong> (you) ·{" "}
                    <button
                      type="button"
                      className="pg-link"
                      onClick={p.onRenameSelf}
                    >
                      Change name
                    </button>
                  </p>
                  {peers.map((peer, i) => (
                    <p key={peer.name + i}>
                      <i
                        style={{ background: peer.color }}
                        aria-hidden="true"
                      />
                      {peer.name}
                    </p>
                  ))}
                  {p.room?.participants.map((peer, i) => (
                    <p key={peer.name + i}>
                      <i aria-hidden="true" />
                      {peer.name} <small>{peer.kind}</small>
                    </p>
                  ))}
                </div>
                {(["edit", "view"] as const).map(
                  (kind) =>
                    secureLinks[kind] && (
                      <div className="pg-link-field" key={kind}>
                        <label htmlFor={"pg-link-" + kind}>
                          {kind === "edit" ? "Edit link" : "View link"}
                        </label>
                        <div>
                          <input
                            id={"pg-link-" + kind}
                            readOnly
                            value={
                              p.secure
                                ? secureLinks[kind]
                                : location.origin +
                                  "/playground#cap=" +
                                  secureLinks[kind]
                            }
                            onFocus={(e) => e.currentTarget.select()}
                          />
                          <button
                            type="button"
                            className="pg-btn"
                            onClick={() =>
                              copy(
                                p.secure
                                  ? secureLinks[kind]!
                                  : location.origin +
                                      "/playground#cap=" +
                                      secureLinks[kind],
                                kind,
                              )
                            }
                          >
                            {copied === kind ? "Copied" : "Copy"}
                          </button>
                        </div>
                      </div>
                    ),
                )}
                <p className="pg-quiet">
                  {p.secure
                    ? "Anyone with a link has its role until the room expires. The encryption key stays in the link and is never sent to the relay."
                    : "Share Edit or View on purpose and keep Owner to yourself. This room is readable by the relay."}
                </p>
                {p.secure && (
                  <details className="pg-details">
                    <summary>Connect an AI agent (encrypted MCP)</summary>
                    <p>
                      Install GopherForge&apos;s JavaScript companion on the
                      agent&apos;s computer (Node.js 22 or later). Setup asks
                      for a nickname and this room&apos;s Edit or View link, and
                      keeps the key on that computer.
                    </p>
                    <pre>{mcpSetup}</pre>
                    <button
                      type="button"
                      className="pg-link"
                      onClick={() => void copy(mcpSetup, "mcp-setup")}
                    >
                      {copied === "mcp-setup"
                        ? "Copied"
                        : "Copy the setup commands"}
                    </button>
                    <p>
                      The agent can read, edit and show its cursor. Its Run or
                      Test requests appear under Recent changes; you review them
                      and press the button yourself.{" "}
                      <a href="/guide/mcp#encrypted-setup">
                        Encrypted MCP setup
                      </a>
                    </p>
                  </details>
                )}
                {p.room && (
                  <details className="pg-details">
                    <summary>Connect an AI agent (remote MCP)</summary>
                    <p>
                      <code>https://gopherforge.app/mcp</code>{" "}
                      <button
                        type="button"
                        className="pg-link"
                        onClick={() =>
                          void copy(
                            "https://gopherforge.app/mcp",
                            "mcp-endpoint",
                          )
                        }
                      >
                        {copied === "mcp-endpoint" ? "Copied" : "Copy"}
                      </button>
                    </p>
                    <p>
                      Ask the assistant to call playground_join with a nickname,
                      read the current revision, make a small change and request
                      Test. You review it and press Test here.{" "}
                      <a href="/guide/mcp">MCP guide</a>
                    </p>
                  </details>
                )}
                {!!(p.secure?.changes.length || p.room?.changes?.length) && (
                  <details className="pg-details" open>
                    <summary>Recent changes</summary>
                    {(p.secure?.changes ?? p.room?.changes ?? [])
                      .slice(-8)
                      .reverse()
                      .map((change) => (
                        <p key={change.id}>
                          <strong>{change.name}</strong>{" "}
                          {change.kind === "request run"
                            ? "asked for Run on"
                            : change.kind === "request test"
                              ? "asked for Test on"
                              : "changed"}{" "}
                          {change.paths.join(", ")}
                        </p>
                      ))}
                  </details>
                )}
                {p.conflict && (
                  <div className="pg-note">
                    <strong>Your draft differs from the shared source.</strong>
                    <p>
                      Export your copy, then load the latest version and reapply
                      your change.
                    </p>
                    <button
                      type="button"
                      className="pg-btn"
                      onClick={p.onLoadLatest}
                    >
                      Load the latest shared source
                    </button>
                  </div>
                )}
                {!!p.secure?.conflicts && (
                  <p className="pg-note">
                    Two people created the same file name. Both copies were kept
                    under conflict names; rename or remove one.
                  </p>
                )}
                {!!p.secure?.deleted.length && (
                  <details className="pg-details">
                    <summary>
                      Recover deleted files ({p.secure.deleted.length})
                    </summary>
                    {p.secure.deleted.map((f) => (
                      <button
                        type="button"
                        className="pg-btn"
                        key={f.id}
                        onClick={() => p.onRestore(f.id)}
                      >
                        Restore {f.path}
                      </button>
                    ))}
                  </details>
                )}
                <div className="pg-share-actions">
                  {p.room && (
                    <button
                      type="button"
                      className="pg-btn"
                      disabled={locked || p.conflict}
                      onClick={p.onPublish}
                    >
                      Publish edits
                    </button>
                  )}
                  {p.room && (p.links.edit ?? p.links.view) && (
                    <a
                      className="pg-btn"
                      href={
                        "gopherforge://playground#cap=" +
                        (p.links.edit ?? p.links.view)
                      }
                    >
                      Open in the app
                    </a>
                  )}
                  <button
                    type="button"
                    className="pg-btn"
                    disabled={running}
                    onClick={p.onLeave}
                  >
                    Leave, keep the files
                  </button>
                  {secureLinks.owner && (
                    <button
                      type="button"
                      className="pg-btn pg-btn-danger"
                      disabled={running}
                      onClick={p.onClose}
                    >
                      Close the room
                    </button>
                  )}
                </div>
              </>
            )}
            <p className="pg-quiet">
              A room is not a backup: export a ZIP before it expires.{" "}
              <a href="/guide/mcp">Rooms, MCP and the app</a>
            </p>
          </aside>
        )}
      </div>

      {p.message && (
        <div className="pg-toast" role="status">
          <span>{p.message}</span>
          <button
            type="button"
            aria-label="Dismiss"
            onClick={() => p.onMessage("")}
          >
            <CloseIcon />
          </button>
        </div>
      )}
      {more && (
        <PopoverMenu
          label="More actions"
          items={moreItems}
          at={more}
          anchor={moreButton.current}
          onClose={() => setMore(null)}
        />
      )}
      <input
        ref={upload}
        type="file"
        accept=".zip,.json"
        hidden
        style={{ display: "none" }}
        onChange={(e) => {
          const file = e.target.files?.[0];
          e.target.value = "";
          if (file) p.onImport(file);
        }}
      />

      {newProject && (
        <Modal label="New project" onClose={() => setNewProject(null)}>
          <form
            className="pg-new-project"
            onSubmit={(e) => {
              e.preventDefault();
              p.onNewProject(newProject);
              if (
                playgroundTemplates.find((t) => t.id === newProject)
                  ?.dependency === "modules"
              )
                setTab("packages");
              setNewProject(null);
            }}
          >
            <h2>Start a new project</h2>
            <p>
              This replaces the files and databases in the editor.{" "}
              <button type="button" className="pg-link" onClick={p.onExport}>
                Export a ZIP
              </button>{" "}
              first to keep them. The templates are the app&apos;s, each built,
              run and tested for Go 1.27.{" "}
              <a href="/templates" target="_blank" rel="noopener">
                Read about them
              </a>
              .
            </p>
            <div className="pg-new-scroll">
              <fieldset className="pg-choices">
                <legend>Start from scratch</legend>
                {(Object.keys(starters) as StarterKind[]).map((key) => (
                  <label
                    key={key}
                    className={
                      "pg-choice" + (newProject === key ? " pg-choice-on" : "")
                    }
                  >
                    <input
                      type="radio"
                      name="pg-starter"
                      checked={newProject === key}
                      onChange={() => setNewProject(key)}
                    />
                    <span>
                      <strong>{starters[key].label}</strong>
                      <small>{starters[key].detail}</small>
                    </span>
                  </label>
                ))}
              </fieldset>
              {templateSections.map((section) => (
                <fieldset className="pg-choices" key={section.id}>
                  <legend>{section.title}</legend>
                  {playgroundTemplates
                    .filter((t) => t.section === section.id)
                    .map((t) => (
                      <label
                        key={t.id}
                        className={
                          "pg-choice" +
                          (newProject === t.id ? " pg-choice-on" : "")
                        }
                      >
                        <input
                          type="radio"
                          name="pg-starter"
                          value={t.id}
                          checked={newProject === t.id}
                          onChange={() => setNewProject(t.id)}
                        />
                        <span>
                          <strong>{t.title}</strong>
                          <small>{t.summary}</small>
                          <small className="pg-choice-note">
                            {dependencyNote(t)}
                          </small>
                        </span>
                      </label>
                    ))}
                </fieldset>
              ))}
            </div>
            <div className="pg-modal-actions">
              <button
                type="button"
                className="pg-btn"
                onClick={() => setNewProject(null)}
              >
                Cancel
              </button>
              <button type="submit" className="pg-btn pg-btn-primary">
                Create project
              </button>
            </div>
          </form>
        </Modal>
      )}
      {pendingDelete && (
        <Modal label="Delete" onClose={() => setPendingDelete(null)}>
          <h2>Delete {baseName(pendingDelete)}?</h2>
          <p>
            {deleting.length > 1 || !entries.includes(pendingDelete)
              ? `${pendingDelete}/ and the ${deleting.length} ${deleting.length === 1 ? "file" : "files"} in it will be removed.`
              : Object.hasOwn(p.databases, pendingDelete)
                ? `The database ${pendingDelete} and all its tables will be removed.`
                : `${pendingDelete} will be removed.`}{" "}
            {p.secure
              ? "Encrypted rooms keep deleted files for recovery."
              : "Export a ZIP first if you might need it."}
          </p>
          <div className="pg-modal-actions">
            <button
              type="button"
              className="pg-btn"
              autoFocus
              onClick={() => setPendingDelete(null)}
            >
              Cancel
            </button>
            <button
              type="button"
              className="pg-btn pg-btn-danger"
              onClick={() => {
                p.onDelete(pendingDelete);
                setPendingDelete(null);
              }}
            >
              Delete
            </button>
          </div>
        </Modal>
      )}
      {p.confirmation && (
        <Modal label="Replace the files" onClose={p.onDismissConfirmation}>
          <h2>Replace the files?</h2>
          <p>{p.confirmation.message}</p>
          <div className="pg-modal-actions">
            <button
              type="button"
              className="pg-btn"
              onClick={p.onDismissConfirmation}
            >
              Keep my files
            </button>
            <button
              type="button"
              className="pg-btn pg-btn-primary"
              onClick={() => {
                p.confirmation!.action();
                p.onDismissConfirmation();
              }}
            >
              Replace
            </button>
          </div>
        </Modal>
      )}
      {p.identityRequest && (
        <Modal label="Your name" onClose={p.onCancelIdentity}>
          <form
            onSubmit={(e) => {
              e.preventDefault();
              try {
                p.onIdentity(nickname(identityName));
              } catch (error) {
                setIdentityError(
                  error instanceof Error ? error.message : "Choose a nickname",
                );
              }
            }}
          >
            <h2>What should others call you?</h2>
            <p>
              {p.identityRequest.reason}. The name appears beside your cursor
              and your changes. It is a label, not a verified identity.
            </p>
            <label className="pg-field">
              <span>Nickname</span>
              <input
                autoFocus
                maxLength={32}
                value={identityName}
                onChange={(e) => setIdentityName(e.target.value)}
                autoComplete="nickname"
                placeholder="For example, Alex"
              />
            </label>
            {identityError && (
              <p className="pg-error" role="alert">
                {identityError}
              </p>
            )}
            <div className="pg-modal-actions">
              <button
                type="button"
                className="pg-btn"
                onClick={p.onCancelIdentity}
              >
                Cancel
              </button>
              <button type="submit" className="pg-btn pg-btn-primary">
                Continue
              </button>
            </div>
          </form>
        </Modal>
      )}
    </div>
  );
}
