"use client";
import { useEffect, useMemo, useRef, useState } from "react";
import { baseName, parentOf } from "@/lib/playground-files";
import {
  ChevronIcon,
  DatabasePlusIcon,
  FileIcon,
  FilePlusIcon,
  FolderIcon,
  FolderPlusIcon,
  MoreIcon,
  PackageIcon,
  SearchIcon,
} from "./PlaygroundIcons";
import {
  PopoverMenu,
  type MenuItem,
  type MenuPlacement,
} from "./PlaygroundMenu";

export type CreateKind = "file" | "folder" | "package" | "database";
type Node = { path: string; folder: boolean };
type Draft =
  | { mode: "create"; kind: CreateKind; parent: string }
  | { mode: "rename"; path: string; folder: boolean };

const hints: Record<CreateKind, string> = {
  file: "Enter creates it. A name without an extension becomes a .go file.",
  folder: "An empty folder stays in this browser until it holds a file.",
  package: "A lowercase Go name. Creates name/name.go with its package clause.",
  database:
    "An empty SQLite database; a name without an extension gets .db. Go opens it by this path.",
};
const placeholders: Record<CreateKind, string> = {
  file: "handler.go",
  folder: "internal",
  package: "mathx",
  database: "app.db",
};

/** Folders first, then files, each level in name order. */
function sortNodes(nodes: Node[]) {
  return nodes.sort((a, b) => {
    const x = a.path.split("/"),
      y = b.path.split("/");
    for (let i = 0; i < Math.min(x.length, y.length); i++) {
      if (x[i] === y[i]) continue;
      const xFolder = i < x.length - 1 || a.folder,
        yFolder = i < y.length - 1 || b.folder;
      if (xFolder !== yFolder) return xFolder ? -1 : 1;
      // Code-point order, like a file manager: greet.go before greet_test.go.
      const a1 = x[i].toLowerCase(),
        b1 = y[i].toLowerCase();
      return a1 < b1 ? -1 : a1 > b1 ? 1 : x[i] < y[i] ? -1 : 1;
    }
    return x.length - y.length;
  });
}

export function ProjectTree(p: {
  paths: string[];
  /** The paths in `paths` that are SQLite databases. */
  databases: string[];
  folders: string[];
  active: string;
  readOnly: boolean;
  onOpen: (path: string) => void;
  onCreate: (kind: CreateKind, parent: string, name: string) => string | null;
  onRename: (path: string, name: string) => string | null;
  onDelete: (path: string) => void;
  onDuplicate: (path: string) => void;
  onDownload: (path: string) => void;
  onMove: (from: string, folder: string) => void;
  onMessage: (message: string) => void;
}) {
  const [collapsed, setCollapsed] = useState<Set<string>>(new Set()),
    [query, setQuery] = useState(""),
    [focus, setFocus] = useState<Node | null>(null),
    [draft, setDraft] = useState<Draft | null>(null),
    [value, setValue] = useState(""),
    [error, setError] = useState(""),
    [menu, setMenu] = useState<{
      node: Node | null;
      at: MenuPlacement;
      anchor: HTMLElement | null;
    } | null>(null),
    [drop, setDrop] = useState<string | null>(null);
  // The live draft, read by blur handlers that may run after it was settled.
  const live = useRef<Draft | null>(null);
  const begin = (next: Draft | null) => {
    live.current = next;
    setDraft(next);
  };
  const nodes = useMemo(() => {
    const dirs = new Set<string>();
    const parents = (path: string) => {
      for (let dir = parentOf(path); dir; dir = parentOf(dir)) dirs.add(dir);
    };
    for (const path of p.paths) parents(path);
    for (const folder of p.folders) {
      dirs.add(folder);
      parents(folder);
    }
    return sortNodes([
      ...[...dirs].map((path) => ({ path, folder: true })),
      ...p.paths.map((path) => ({ path, folder: false })),
    ]);
  }, [p.paths, p.folders]);
  // A file opened or created elsewhere becomes where new items go.
  useEffect(() => setFocus(null), [p.active]);
  const needle = query.trim().toLowerCase();
  const rows = nodes.filter((n) =>
    needle
      ? n.path.toLowerCase().includes(needle) ||
        (n.folder &&
          p.paths.some(
            (f) =>
              f.startsWith(n.path + "/") && f.toLowerCase().includes(needle),
          ))
      : ![...collapsed].some((c) => n.path.startsWith(c + "/")),
  );
  // New items go where the person is working: the selected folder, or the
  // folder of the selected file.
  const target = focus
    ? focus.folder
      ? focus.path
      : parentOf(focus.path)
    : parentOf(p.active);
  const isEmptyFolder = (path: string) =>
    !p.paths.some((f) => f.startsWith(path + "/"));

  function expand(path: string) {
    setCollapsed((old) => {
      const next = new Set(
        [...old].filter((c) => c !== path && !path.startsWith(c + "/")),
      );
      return next.size === old.size ? old : next;
    });
  }
  function toggle(path: string) {
    setCollapsed((old) => {
      const next = new Set(old);
      if (next.has(path)) next.delete(path);
      else next.add(path);
      return next;
    });
  }
  function startCreate(kind: CreateKind, parent: string) {
    if (p.readOnly) return;
    if (parent) expand(parent);
    setQuery("");
    setError("");
    setValue("");
    begin({ mode: "create", kind, parent });
  }
  function startRename(node: Node) {
    if (p.readOnly || node.path === "main.go") return;
    setError("");
    setValue(baseName(node.path));
    begin({ mode: "rename", path: node.path, folder: node.folder });
  }
  function finish(fromBlur: boolean) {
    const current = live.current;
    if (!current) return;
    const name = value.trim();
    if (
      !name ||
      (current.mode === "rename" && name === baseName(current.path))
    ) {
      begin(null);
      return;
    }
    const problem =
      current.mode === "create"
        ? p.onCreate(current.kind, current.parent, name)
        : p.onRename(current.path, name);
    if (!problem) begin(null);
    else if (fromBlur) {
      // Leaving the field abandons it; say why instead of losing the reason.
      begin(null);
      p.onMessage(problem);
    } else setError(problem);
  }
  function openMenu(
    node: Node | null,
    at: MenuPlacement,
    anchor: HTMLElement | null,
  ) {
    setMenu({ node, at, anchor });
  }
  function menuItems(node: Node | null): MenuItem[] {
    const ro = p.readOnly;
    if (!node || node.folder) {
      const dir = node?.path ?? "";
      return [
        {
          label: "New file",
          onSelect: () => startCreate("file", dir),
          disabled: ro,
        },
        {
          label: "New folder",
          onSelect: () => startCreate("folder", dir),
          disabled: ro,
        },
        {
          label: "New package",
          onSelect: () => startCreate("package", dir),
          disabled: ro,
        },
        {
          label: "New SQLite database",
          onSelect: () => startCreate("database", dir),
          disabled: ro,
        },
        ...(node
          ? ([
              "separator",
              {
                label: "Rename",
                hint: "F2",
                onSelect: () => startRename(node),
                disabled: ro,
              },
              { label: "Copy path", onSelect: () => copyPath(node.path) },
              "separator",
              {
                label: "Delete folder",
                hint: "Del",
                danger: true,
                onSelect: () => p.onDelete(node.path),
                disabled: ro,
              },
            ] as MenuItem[])
          : []),
      ];
    }
    const fixed = node.path === "main.go",
      database = p.databases.includes(node.path);
    return [
      { label: "Open", onSelect: () => p.onOpen(node.path) },
      "separator",
      {
        label: "Rename",
        hint: "F2",
        onSelect: () => startRename(node),
        disabled: ro || fixed,
      },
      {
        label: "Duplicate",
        onSelect: () => p.onDuplicate(node.path),
        disabled: ro,
      },
      {
        label: database ? "Download .db file" : "Download",
        onSelect: () => p.onDownload(node.path),
      },
      { label: "Copy path", onSelect: () => copyPath(node.path) },
      "separator",
      {
        label: database ? "Delete database" : "Delete file",
        hint: "Del",
        danger: true,
        onSelect: () => p.onDelete(node.path),
        disabled: ro || fixed,
      },
    ];
  }
  function copyPath(path: string) {
    navigator.clipboard
      .writeText(path)
      .then(() => p.onMessage("Copied " + path))
      .catch(() => p.onMessage("Copy is unavailable in this browser."));
  }
  const draftKind: CreateKind | "rename" | null = draft
    ? draft.mode === "create"
      ? draft.kind
      : "rename"
    : null;
  const field = (depth: number) => (
    <input
      className="pg-tree-input"
      autoFocus
      aria-label={
        draftKind === "rename"
          ? "New name"
          : draftKind === "package"
            ? "Package name"
            : draftKind === "folder"
              ? "Folder name"
              : draftKind === "database"
                ? "Database name"
                : "File name"
      }
      aria-invalid={!!error}
      aria-describedby="pg-tree-feedback"
      placeholder={
        draftKind && draftKind !== "rename"
          ? placeholders[draftKind]
          : undefined
      }
      value={value}
      spellCheck={false}
      autoCapitalize="off"
      autoComplete="off"
      style={{ minWidth: 0 }}
      data-depth={depth}
      onChange={(e) => {
        setValue(e.target.value);
        setError("");
      }}
      onFocus={(e) => {
        // Select the stem so typing replaces "handler" and keeps ".go".
        const dot = e.currentTarget.value.lastIndexOf(".");
        if (draftKind === "rename" && dot > 0)
          e.currentTarget.setSelectionRange(0, dot);
        else e.currentTarget.select();
      }}
      onClick={(e) => e.stopPropagation()}
      onKeyDown={(e) => {
        e.stopPropagation();
        if (e.key === "Enter") {
          e.preventDefault();
          finish(false);
        } else if (e.key === "Escape") {
          e.preventDefault();
          begin(null);
        }
      }}
      onBlur={() => finish(true)}
    />
  );
  const feedback = (depth: number) =>
    draftKind && (
      <p
        id="pg-tree-feedback"
        className={error ? "pg-tree-error" : "pg-tree-hint"}
        role={error ? "alert" : undefined}
        style={{ paddingLeft: 30 + depth * 14 }}
      >
        {error ||
          (draftKind === "rename"
            ? "Enter renames it. A path with / moves it."
            : hints[draftKind])}
      </p>
    );
  const creating = draft?.mode === "create" ? draft : null;
  const creationIndex = creating
    ? creating.parent
      ? rows.findIndex((n) => n.folder && n.path === creating.parent) + 1
      : 0
    : -1;
  const creationDepth = creating?.parent
    ? creating.parent.split("/").length
    : 0;
  const creationRow = creating && (
    <div key="pg-draft" className="pg-tree-draft">
      <div
        className="pg-tree-row pg-tree-editing"
        style={{ paddingLeft: 8 + creationDepth * 14 }}
      >
        <span className="pg-tree-twisty" />
        {creating.kind === "file" ? (
          <FileIcon path={value.includes(".") ? value : value + ".go"} />
        ) : creating.kind === "database" ? (
          <FileIcon path={value} database />
        ) : creating.kind === "package" ? (
          <PackageIcon className="pg-icon-folder" />
        ) : (
          <FolderIcon className="pg-icon-folder" />
        )}
        {field(creationDepth)}
      </div>
      {feedback(creationDepth)}
    </div>
  );

  return (
    <div className="pg-tree-wrap">
      <div className="pg-files-head">
        <span className="pg-eyebrow">Files</span>
        <div className="pg-files-actions">
          <button
            type="button"
            aria-label="New file"
            title={
              "New file in " + (target ? target + "/" : "the project root")
            }
            disabled={p.readOnly}
            onClick={() => startCreate("file", target)}
          >
            <FilePlusIcon />
          </button>
          <button
            type="button"
            aria-label="New folder"
            title={
              "New folder in " + (target ? target + "/" : "the project root")
            }
            disabled={p.readOnly}
            onClick={() => startCreate("folder", target)}
          >
            <FolderPlusIcon />
          </button>
          <button
            type="button"
            aria-label="New package"
            title={
              "New Go package in " +
              (target ? target + "/" : "the project root")
            }
            disabled={p.readOnly}
            onClick={() => startCreate("package", target)}
          >
            <PackageIcon />
          </button>
          <button
            type="button"
            aria-label="New SQLite database"
            title={
              "New SQLite database in " +
              (target ? target + "/" : "the project root")
            }
            disabled={p.readOnly}
            onClick={() => startCreate("database", target)}
          >
            <DatabasePlusIcon />
          </button>
        </div>
      </div>
      <label className="pg-files-search">
        <SearchIcon />
        <input
          type="search"
          aria-label="Find a file"
          placeholder="Find a file"
          value={query}
          onChange={(e) => setQuery(e.target.value)}
        />
      </label>
      <div
        role="tree"
        aria-label="Project files"
        className={"pg-tree" + (drop === "" ? " pg-tree-drop-root" : "")}
        onDragOver={(e) => {
          if (!p.readOnly) {
            e.preventDefault();
            setDrop("");
          }
        }}
        onDragLeave={(e) => {
          if (e.currentTarget === e.target) setDrop(null);
        }}
        onDrop={(e) => {
          e.preventDefault();
          setDrop(null);
          const from = e.dataTransfer.getData("application/x-gopherforge-path");
          if (from && !p.readOnly && parentOf(from) !== "") p.onMove(from, "");
        }}
        onContextMenu={(e) => {
          if (e.target !== e.currentTarget) return;
          e.preventDefault();
          openMenu(null, { x: e.clientX, y: e.clientY }, null);
        }}
      >
        {creationIndex === 0 && creationRow}
        {rows.map((node, index) => {
          const depth = node.path.split("/").length - 1,
            open = !collapsed.has(node.path) || !!needle,
            selected = !node.folder && node.path === p.active,
            focused = focus?.folder && node.folder && focus.path === node.path,
            renaming = draft?.mode === "rename" && draft.path === node.path;
          return [
            <div
              key={node.path}
              className={
                "pg-tree-row" +
                (selected ? " pg-tree-selected" : "") +
                (focused ? " pg-tree-focused" : "") +
                (drop === node.path ? " pg-tree-drop" : "") +
                (renaming ? " pg-tree-editing" : "")
              }
              role="treeitem"
              aria-level={depth + 1}
              aria-expanded={node.folder ? open : undefined}
              aria-selected={selected}
              tabIndex={
                selected ||
                (!rows.some((r) => r.path === p.active) && index === 0)
                  ? 0
                  : -1
              }
              style={{ paddingLeft: 8 + depth * 14 }}
              title={node.path}
              draggable={!p.readOnly && node.path !== "main.go" && !renaming}
              onDragStart={(e) => {
                e.dataTransfer.setData(
                  "application/x-gopherforge-path",
                  node.path,
                );
                e.dataTransfer.effectAllowed = "move";
              }}
              onDragOver={(e) => {
                if (!node.folder || p.readOnly) return;
                e.preventDefault();
                e.stopPropagation();
                setDrop(node.path);
              }}
              onDragLeave={() => setDrop((d) => (d === node.path ? null : d))}
              onDrop={(e) => {
                if (!node.folder) return;
                e.preventDefault();
                e.stopPropagation();
                setDrop(null);
                const from = e.dataTransfer.getData(
                  "application/x-gopherforge-path",
                );
                if (
                  from &&
                  !p.readOnly &&
                  from !== node.path &&
                  !node.path.startsWith(from + "/") &&
                  parentOf(from) !== node.path
                )
                  p.onMove(from, node.path);
              }}
              onClick={() => {
                setFocus(node);
                if (node.folder) toggle(node.path);
                else p.onOpen(node.path);
              }}
              onContextMenu={(e) => {
                e.preventDefault();
                setFocus(node);
                openMenu(node, { x: e.clientX, y: e.clientY }, e.currentTarget);
              }}
              onKeyDown={(e) => {
                const all = [
                  ...e.currentTarget
                    .closest('[role="tree"]')!
                    .querySelectorAll<HTMLElement>('[role="treeitem"]'),
                ];
                const at = all.indexOf(e.currentTarget);
                if (e.key === "ArrowDown" || e.key === "ArrowUp") {
                  e.preventDefault();
                  all[
                    Math.max(
                      0,
                      Math.min(
                        all.length - 1,
                        at + (e.key === "ArrowDown" ? 1 : -1),
                      ),
                    )
                  ]?.focus();
                } else if (e.key === "Enter" || e.key === " ") {
                  e.preventDefault();
                  setFocus(node);
                  if (node.folder) toggle(node.path);
                  else p.onOpen(node.path);
                } else if (e.key === "F2") {
                  e.preventDefault();
                  startRename(node);
                } else if (
                  (e.key === "Delete" || e.key === "Backspace") &&
                  !p.readOnly &&
                  node.path !== "main.go"
                ) {
                  e.preventDefault();
                  p.onDelete(node.path);
                } else if (
                  e.key === "ContextMenu" ||
                  (e.key === "F10" && e.shiftKey)
                ) {
                  e.preventDefault();
                  const box = e.currentTarget.getBoundingClientRect();
                  openMenu(
                    node,
                    { x: box.left + 24, y: box.bottom },
                    e.currentTarget,
                  );
                } else if (e.key === "ArrowLeft" && node.folder && open) {
                  e.preventDefault();
                  toggle(node.path);
                } else if (e.key === "ArrowRight" && node.folder && !open) {
                  e.preventDefault();
                  toggle(node.path);
                }
              }}
            >
              <span className="pg-tree-twisty">
                {node.folder && (
                  <ChevronIcon className={open ? "pg-open" : undefined} />
                )}
              </span>
              {node.folder ? (
                <FolderIcon open={open} className="pg-icon-folder" />
              ) : (
                <FileIcon
                  path={node.path}
                  database={p.databases.includes(node.path)}
                />
              )}
              {renaming ? (
                field(depth)
              ) : (
                <span className="pg-tree-name">{baseName(node.path)}</span>
              )}
              {node.folder && !renaming && isEmptyFolder(node.path) && (
                <span className="pg-tree-badge">empty</span>
              )}
              {!renaming && (
                <button
                  type="button"
                  className="pg-tree-more"
                  aria-label={"Actions for " + node.path}
                  aria-haspopup="menu"
                  aria-expanded={menu?.node?.path === node.path}
                  onClick={(e) => {
                    e.stopPropagation();
                    if (menu?.node?.path === node.path) {
                      setMenu(null);
                      return;
                    }
                    const box = e.currentTarget.getBoundingClientRect();
                    setFocus(node);
                    openMenu(
                      node,
                      { x: box.right, y: box.bottom + 4, align: "end" },
                      e.currentTarget,
                    );
                  }}
                >
                  <MoreIcon />
                </button>
              )}
            </div>,
            renaming ? (
              <div key={node.path + ":feedback"}>{feedback(depth)}</div>
            ) : null,
            index + 1 === creationIndex ? creationRow : null,
          ];
        })}
        {!rows.length && (
          <p className="pg-tree-empty">No file matches “{query}”.</p>
        )}
      </div>
      {menu && (
        <PopoverMenu
          label={
            menu.node
              ? "Actions for " + menu.node.path
              : "New in the project root"
          }
          items={menuItems(menu.node)}
          at={menu.at}
          anchor={menu.anchor}
          onClose={() => setMenu(null)}
        />
      )}
    </div>
  );
}
