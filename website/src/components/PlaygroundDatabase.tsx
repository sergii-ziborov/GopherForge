"use client";
import { useEffect, useRef, useState } from "react";
import {
  exportBytes,
  loadSQLite,
  openBytes,
  quoteName,
  runScript,
  type DB,
  type SQLValue,
  type SQLite3,
  type ScriptResult,
} from "@/lib/sqlite-engine";
import { goSnippet } from "@/lib/playground-sqlite";
import { sameContent } from "@/lib/sqlite-bridge";
import {
  CloseIcon,
  GearIcon,
  PlayIcon,
  PlusIcon,
  TableIcon,
  TrashIcon,
  ViewIcon,
} from "./PlaygroundIcons";

type Table = {
  name: string;
  type: "table" | "view";
  sql: string;
  rows: number;
};
type Column = {
  name: string;
  type: string;
  notNull: boolean;
  primaryKey: boolean;
  hidden: boolean;
};
type Grid = {
  columns: Column[];
  rows: { id: bigint | null; values: SQLValue[] }[];
  editable: boolean;
  total: number;
};
const pageSize = 100;

export function show(value: SQLValue) {
  if (value === null) return "NULL";
  if (value instanceof Uint8Array) return `BLOB · ${value.length} bytes`;
  return String(value);
}

/** Turns typed text into a value for a column of `declared` type. */
export function typed(text: string, declared: string): SQLValue {
  const type = declared.toUpperCase();
  if (type.includes("INT") && /^[-+]?\d{1,19}$/.test(text.trim()))
    return BigInt(text.trim());
  if (
    /REAL|FLOA|DOUB|NUM|DEC/.test(type) &&
    text.trim() !== "" &&
    Number.isFinite(Number(text))
  )
    return Number(text);
  return text;
}

const newTable = `CREATE TABLE notes (
  id    INTEGER PRIMARY KEY,
  title TEXT    NOT NULL,
  done  INTEGER NOT NULL DEFAULT 0
) STRICT;`;

/**
 * A SQLite database in the project: its tables, their rows (editable where
 * a table has a rowid), its settings, and a small SQL console. Every change
 * exports the database and hands the bytes back to the Playground.
 */
export function DatabaseView(p: {
  path: string;
  bytes: Uint8Array;
  readOnly: boolean;
  driverInstalled: boolean;
  onChange: (bytes: Uint8Array) => void;
  onAddDriver: () => void;
  onDownload: () => void;
  onReplace: (file: File) => void;
  onMessage: (message: string) => void;
}) {
  const [sqlite, setSQLite] = useState<SQLite3 | null>(null),
    [failure, setFailure] = useState(""),
    [tables, setTables] = useState<Table[]>([]),
    [selected, setSelected] = useState(""),
    [grid, setGrid] = useState<Grid | null>(null),
    [offset, setOffset] = useState(0),
    [editing, setEditing] = useState<{
      row: number;
      column: number;
      text: string;
    } | null>(null),
    [adding, setAdding] = useState<Record<string, string> | null>(null),
    [problem, setProblem] = useState(""),
    [schema, setSchema] = useState(false),
    [settings, setSettings] = useState(false),
    [info, setInfo] = useState({ size: 0, pages: 0, pageSize: 0, version: 0 }),
    [sql, setSQL] = useState(""),
    [answer, setAnswer] = useState<{
      result?: ScriptResult;
      changes?: number;
      statements?: number;
      error?: string;
      ms?: number;
    } | null>(null),
    [userVersion, setUserVersion] = useState("0");
  const db = useRef<DB | null>(null),
    produced = useRef<Uint8Array | null>(null),
    replace = useRef<HTMLInputElement>(null),
    sqlField = useRef<HTMLTextAreaElement>(null);

  useEffect(() => {
    let cancelled = false;
    loadSQLite()
      .then((s) => !cancelled && setSQLite(s))
      .catch(
        (e) =>
          !cancelled && setFailure(e instanceof Error ? e.message : String(e)),
      );
    return () => {
      cancelled = true;
    };
  }, []);
  // A run, an import or another file reopens the database; the bytes this
  // view produced itself are already open.
  useEffect(() => {
    if (!sqlite || p.bytes === produced.current) return;
    try {
      db.current?.close();
      db.current = openBytes(sqlite, p.bytes);
      produced.current = p.bytes;
      setFailure("");
      refresh(selected);
    } catch (e) {
      db.current = null;
      setFailure(e instanceof Error ? e.message : String(e));
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [sqlite, p.bytes]);
  useEffect(() => () => db.current?.close(), []);
  useEffect(() => {
    setSelected("");
    setOffset(0);
    setAnswer(null);
    setEditing(null);
    setAdding(null);
    setProblem("");
  }, [p.path]);

  function query(text: string, args: SQLValue[] = []) {
    return runScript(
      sqlite!,
      db.current!,
      text,
      args.map((value) => ({ value })),
    );
  }
  function refresh(table = selected, from = offset) {
    if (!sqlite || !db.current) return;
    const list = query(
      "SELECT name, type, sql FROM sqlite_schema WHERE type IN ('table', 'view') AND name NOT LIKE 'sqlite_%' ORDER BY type, name",
    ).at(-1)!;
    const found: Table[] = list.rows.map(([name, type, text]) => {
      let rows = 0;
      try {
        rows = Number(
          query(`SELECT count(*) FROM ${quoteName(String(name))}`).at(-1)!
            .rows[0][0],
        );
      } catch {
        rows = 0;
      }
      return {
        name: String(name),
        type: type as Table["type"],
        sql: String(text ?? ""),
        rows,
      };
    });
    setTables(found);
    const pick = found.some((t) => t.name === table)
      ? table
      : (found[0]?.name ?? "");
    setSelected(pick);
    const pragma = (name: string) =>
      Number(query("PRAGMA " + name).at(-1)!.rows[0]?.[0] ?? 0);
    setInfo({
      size: p.bytes.length,
      pages: pragma("page_count"),
      pageSize: pragma("page_size"),
      version: pragma("user_version"),
    });
    setUserVersion(String(pragma("user_version")));
    loadGrid(pick, found, from);
  }
  function loadGrid(table: string, list = tables, from = offset) {
    const entry = list.find((t) => t.name === table);
    if (!entry) {
      setGrid(null);
      return;
    }
    const name = quoteName(table);
    const columns: Column[] = query(`PRAGMA table_xinfo(${name})`)
      .at(-1)!
      .rows.map((r) => ({
        name: String(r[1]),
        type: String(r[2] ?? ""),
        notNull: Number(r[3]) === 1,
        primaryKey: Number(r[5]) > 0,
        hidden: Number(r[6]) !== 0,
      }));
    let editable = entry.type === "table";
    if (editable) {
      const flags = query("SELECT wr FROM pragma_table_list WHERE name = ?", [
        table,
      ]).at(-1)!;
      editable = Number(flags.rows[0]?.[0] ?? 0) === 0;
    }
    const visible = columns.filter((c) => !c.hidden);
    const result = query(
      `SELECT ${editable ? "rowid, " : ""}${visible.map((c) => quoteName(c.name)).join(", ") || "*"} FROM ${name} LIMIT ${pageSize} OFFSET ${from}`,
    ).at(-1)!;
    setGrid({
      columns: visible,
      editable,
      total: entry.rows,
      rows: result.rows.map((r) => ({
        id: editable ? (r[0] as bigint) : null,
        values: editable ? r.slice(1) : r,
      })),
    });
  }
  /** Runs SQL that changes the database, then saves and redraws. */
  function write(text: string, args: SQLValue[] = []) {
    if (p.readOnly) {
      p.onMessage("Stop the program before changing its database.");
      return false;
    }
    try {
      const results = query(text, args);
      save();
      return results;
    } catch (e) {
      setProblem(e instanceof Error ? e.message : String(e));
      return false;
    }
  }
  function save() {
    const bytes = exportBytes(sqlite!, db.current!);
    produced.current = bytes;
    p.onChange(bytes);
    setProblem("");
    refreshAfter(bytes.length);
  }
  function refreshAfter(size: number) {
    refresh();
    setInfo((old) => ({ ...old, size }));
  }
  function choose(table: string) {
    setSelected(table);
    setOffset(0);
    setEditing(null);
    setAdding(null);
    setProblem("");
    loadGrid(table, tables, 0);
  }
  function commitEdit() {
    if (!editing || !grid) return;
    const row = grid.rows[editing.row],
      column = grid.columns[editing.column];
    setEditing(null);
    if (
      show(row.values[editing.column]) === editing.text &&
      row.values[editing.column] !== null
    )
      return;
    write(
      `UPDATE ${quoteName(selected)} SET ${quoteName(column.name)} = ? WHERE rowid = ?`,
      [typed(editing.text, column.type), row.id],
    );
  }
  function setNull(row: number, column: number) {
    if (!grid) return;
    setEditing(null);
    write(
      `UPDATE ${quoteName(selected)} SET ${quoteName(grid.columns[column].name)} = NULL WHERE rowid = ?`,
      [grid.rows[row].id],
    );
  }
  function insert() {
    if (!adding || !grid) return;
    const given = grid.columns.filter((c) => (adding[c.name] ?? "") !== "");
    const ok = write(
      given.length
        ? `INSERT INTO ${quoteName(selected)} (${given.map((c) => quoteName(c.name)).join(", ")}) VALUES (${given.map(() => "?").join(", ")})`
        : `INSERT INTO ${quoteName(selected)} DEFAULT VALUES`,
      given.map((c) => typed(adding[c.name], c.type)),
    );
    if (ok) setAdding(null);
  }
  function runConsole() {
    const text = sql.trim();
    if (!text || !sqlite || !db.current) return;
    const started = performance.now();
    try {
      const results = runScript(sqlite, db.current, text, [], 500);
      const wrote = results.some((r) => !r.readOnly);
      if (wrote && p.readOnly) {
        // Too late to refuse; reopen from the saved bytes instead.
        db.current.close();
        db.current = openBytes(sqlite, p.bytes);
        setAnswer({
          error:
            "Stop the program before changing its database. Nothing was saved.",
        });
        return;
      }
      if (wrote) save();
      setAnswer({
        result: [...results].reverse().find((r) => r.columns.length),
        changes: results.reduce((n, r) => n + (r.readOnly ? 0 : r.changes), 0),
        statements: results.length,
        ms: performance.now() - started,
      });
    } catch (e) {
      setAnswer({ error: e instanceof Error ? e.message : String(e) });
      // A failed statement may have left part of a script applied.
      if (db.current && !sqlite.capi.sqlite3_get_autocommit(db.current.pointer))
        db.current.exec("ROLLBACK");
      if (db.current && !sameContent(exportBytes(sqlite, db.current), p.bytes))
        save();
    }
  }
  function dropTable(table: Table) {
    if (
      !window.confirm(
        `Delete the ${table.type} ${table.name} and all its rows?`,
      )
    )
      return;
    write(
      `DROP ${table.type === "view" ? "VIEW" : "TABLE"} ${quoteName(table.name)}`,
    );
  }
  function snippet(text: string) {
    setSQL(text);
    requestAnimationFrame(() => sqlField.current?.focus());
  }

  const current = tables.find((t) => t.name === selected);
  const pages = grid ? Math.max(1, Math.ceil(grid.total / pageSize)) : 1;

  if (failure && !db.current)
    return (
      <div className="pg-db pg-db-failed">
        <p role="alert">{failure}</p>
        <div className="pg-db-actions">
          <button type="button" className="pg-chip" onClick={p.onDownload}>
            Download the file
          </button>
          <button
            type="button"
            className="pg-chip"
            disabled={p.readOnly}
            onClick={() => replace.current?.click()}
          >
            Replace with a SQLite file…
          </button>
        </div>
        <input
          ref={replace}
          type="file"
          accept=".db,.sqlite,.sqlite3,.db3,application/vnd.sqlite3,application/x-sqlite3"
          hidden
          style={{ display: "none" }}
          onChange={(e) => {
            const file = e.target.files?.[0];
            e.target.value = "";
            if (file) p.onReplace(file);
          }}
        />
      </div>
    );
  if (!sqlite || !db.current)
    return <p className="pg-editor-loading">Loading SQLite…</p>;

  return (
    <div className="pg-db" aria-label={"Database " + p.path}>
      <aside className="pg-db-tables" aria-label="Tables and views">
        <div className="pg-db-head">
          <span className="pg-eyebrow">Tables</span>
          <button
            type="button"
            className="pg-db-icon"
            aria-label="New table"
            title="New table: writes a CREATE TABLE in the SQL console"
            disabled={p.readOnly}
            onClick={() => snippet(newTable)}
          >
            <PlusIcon />
          </button>
        </div>
        {tables.length ? (
          <ul>
            {tables.map((t) => (
              <li key={t.name}>
                <button
                  type="button"
                  className={t.name === selected ? "pg-db-on" : undefined}
                  aria-current={t.name === selected}
                  onClick={() => choose(t.name)}
                  title={t.type === "view" ? "View" : "Table"}
                >
                  {t.type === "view" ? <ViewIcon /> : <TableIcon />}
                  <span>{t.name}</span>
                  <small>{t.rows}</small>
                </button>
              </li>
            ))}
          </ul>
        ) : (
          <p className="pg-db-empty">
            No tables yet. Create one with{" "}
            <button
              type="button"
              className="pg-link"
              onClick={() => snippet(newTable)}
            >
              CREATE TABLE
            </button>
            , or run a Go program that does.
          </p>
        )}
        <select
          className="pg-db-select"
          aria-label="Table"
          value={selected}
          onChange={(e) => choose(e.target.value)}
        >
          {tables.map((t) => (
            <option key={t.name} value={t.name}>
              {t.name} ({t.rows})
            </option>
          ))}
        </select>
      </aside>

      <section className="pg-db-main">
        <div className="pg-db-bar">
          <strong title={p.path}>{current ? current.name : p.path}</strong>
          {current && (
            <span className="pg-db-meta">
              {current.type} · {current.rows}{" "}
              {current.rows === 1 ? "row" : "rows"}
              {grid && !grid.editable && current.type === "table"
                ? " · read-only here (WITHOUT ROWID)"
                : ""}
            </span>
          )}
          <span className="pg-db-spacer" />
          {current && (
            <>
              <button
                type="button"
                className="pg-chip"
                aria-pressed={schema}
                onClick={() => setSchema((v) => !v)}
              >
                Schema
              </button>
              {grid?.editable && (
                <button
                  type="button"
                  className="pg-chip"
                  disabled={p.readOnly || !!adding}
                  onClick={() => setAdding({})}
                >
                  <PlusIcon /> Row
                </button>
              )}
              <button
                type="button"
                className="pg-db-icon"
                aria-label={"Delete " + current.name}
                title={"Delete " + current.type}
                disabled={p.readOnly}
                onClick={() => dropTable(current)}
              >
                <TrashIcon />
              </button>
            </>
          )}
          <button
            type="button"
            className="pg-chip"
            aria-expanded={settings}
            onClick={() => setSettings((v) => !v)}
          >
            <GearIcon /> Settings
          </button>
        </div>
        {problem && (
          <p className="pg-db-problem" role="alert">
            {problem}
            <button
              type="button"
              aria-label="Dismiss"
              onClick={() => setProblem("")}
            >
              <CloseIcon />
            </button>
          </p>
        )}
        {settings && (
          <div
            className="pg-db-settings"
            role="region"
            aria-label="Database settings"
            onKeyDown={(e) => {
              if (e.key === "Escape") setSettings(false);
            }}
          >
            <div>
              <h3>Use it from Go</h3>
              <pre>{goSnippet(p.path)}</pre>
              <div className="pg-db-actions">
                <button
                  type="button"
                  className="pg-chip"
                  onClick={() =>
                    navigator.clipboard
                      .writeText(goSnippet(p.path))
                      .then(() => p.onMessage("Copied the Go code."))
                      .catch(() => p.onMessage("Copy is unavailable here."))
                  }
                >
                  Copy
                </button>
                {p.driverInstalled ? (
                  <span className="pg-db-ok">
                    ✓ gopherforge.app/sqlite is in vendor/
                  </span>
                ) : (
                  <button
                    type="button"
                    className="pg-chip pg-chip-strong"
                    disabled={p.readOnly}
                    onClick={p.onAddDriver}
                  >
                    Add the SQLite driver
                  </button>
                )}
              </div>
              <p className="pg-db-note">
                Run and Debug keep what the program writes here; Test works on a
                copy. <code>/sandbox/{p.path}</code> works too, as in the app.
              </p>
            </div>
            <div>
              <h3>Database</h3>
              <dl>
                <dt>Size</dt>
                <dd>
                  {(info.size / 1024).toFixed(1)} KiB · {info.pages} pages of{" "}
                  {info.pageSize} bytes
                </dd>
                <dt>SQLite</dt>
                <dd>{sqlite.version.libVersion}</dd>
              </dl>
              <label className="pg-db-pragma">
                <span>user_version</span>
                <input
                  type="number"
                  min={0}
                  max={2147483647}
                  value={userVersion}
                  disabled={p.readOnly}
                  onChange={(e) => setUserVersion(e.target.value)}
                />
                <button
                  type="button"
                  className="pg-chip"
                  disabled={
                    p.readOnly ||
                    userVersion === String(info.version) ||
                    !/^\d{1,10}$/.test(userVersion)
                  }
                  onClick={() =>
                    write(`PRAGMA user_version = ${Number(userVersion)}`)
                  }
                >
                  Save
                </button>
              </label>
              <div className="pg-db-actions">
                <button
                  type="button"
                  className="pg-chip"
                  onClick={() =>
                    snippet(
                      "PRAGMA integrity_check;\nPRAGMA foreign_key_check;",
                    )
                  }
                >
                  Check
                </button>
                <button
                  type="button"
                  className="pg-chip"
                  disabled={p.readOnly}
                  onClick={() => {
                    if (write("VACUUM")) p.onMessage("Database compacted.");
                  }}
                >
                  Compact
                </button>
                <button
                  type="button"
                  className="pg-chip"
                  onClick={p.onDownload}
                >
                  Download .db
                </button>
                <button
                  type="button"
                  className="pg-chip"
                  disabled={p.readOnly}
                  onClick={() => replace.current?.click()}
                >
                  Replace from file…
                </button>
              </div>
              <p className="pg-db-note">
                Kept in this browser. Export ZIP includes databases; rooms and
                share links carry source only.
              </p>
            </div>
          </div>
        )}
        {schema && current && <pre className="pg-db-schema">{current.sql}</pre>}
        <div className="pg-db-grid">
          {grid && (
            <table>
              <thead>
                <tr>
                  {grid.editable && <th className="pg-db-rowid">rowid</th>}
                  {grid.columns.map((c) => (
                    <th
                      key={c.name}
                      title={[
                        c.type,
                        c.primaryKey && "PRIMARY KEY",
                        c.notNull && "NOT NULL",
                      ]
                        .filter(Boolean)
                        .join(" ")}
                    >
                      {c.name}
                      <small>
                        {c.type || "any"}
                        {c.primaryKey ? " · pk" : ""}
                      </small>
                    </th>
                  ))}
                  {grid.editable && <th aria-label="Actions" />}
                </tr>
              </thead>
              <tbody>
                {adding && (
                  <tr className="pg-db-adding">
                    {grid.editable && <td className="pg-db-rowid">new</td>}
                    {grid.columns.map((c, i) => (
                      <td key={c.name}>
                        <input
                          autoFocus={i === 0}
                          aria-label={c.name}
                          placeholder={
                            c.primaryKey && /INT/i.test(c.type)
                              ? "auto"
                              : c.notNull
                                ? "required"
                                : "NULL"
                          }
                          value={adding[c.name] ?? ""}
                          onChange={(e) =>
                            setAdding({ ...adding, [c.name]: e.target.value })
                          }
                          onKeyDown={(e) => {
                            if (e.key === "Enter") {
                              e.preventDefault();
                              insert();
                            } else if (e.key === "Escape") setAdding(null);
                          }}
                        />
                      </td>
                    ))}
                    <td className="pg-db-row-actions">
                      <button
                        type="button"
                        className="pg-chip pg-chip-strong"
                        onClick={insert}
                      >
                        Add
                      </button>
                      <button
                        type="button"
                        className="pg-db-icon"
                        aria-label="Cancel"
                        onClick={() => setAdding(null)}
                      >
                        <CloseIcon />
                      </button>
                    </td>
                  </tr>
                )}
                {grid.rows.map((row, r) => (
                  <tr key={String(row.id ?? r)}>
                    {grid.editable && (
                      <td className="pg-db-rowid">{String(row.id)}</td>
                    )}
                    {row.values.map((value, c) =>
                      editing && editing.row === r && editing.column === c ? (
                        <td key={c} className="pg-db-editing">
                          <input
                            autoFocus
                            aria-label={grid.columns[c].name}
                            value={editing.text}
                            onChange={(e) =>
                              setEditing({ ...editing, text: e.target.value })
                            }
                            onBlur={commitEdit}
                            onKeyDown={(e) => {
                              if (e.key === "Enter") {
                                e.preventDefault();
                                commitEdit();
                              } else if (e.key === "Escape") {
                                e.preventDefault();
                                setEditing(null);
                              }
                            }}
                          />
                          <button
                            type="button"
                            title="Set NULL"
                            onMouseDown={(e) => e.preventDefault()}
                            onClick={() => setNull(r, c)}
                          >
                            NULL
                          </button>
                        </td>
                      ) : (
                        <td
                          key={c}
                          className={
                            value === null
                              ? "pg-db-null"
                              : typeof value === "bigint" ||
                                  typeof value === "number"
                                ? "pg-db-number"
                                : undefined
                          }
                          title={
                            grid.editable && !(value instanceof Uint8Array)
                              ? "Double-click to edit"
                              : undefined
                          }
                          onDoubleClick={() => {
                            if (
                              !grid.editable ||
                              p.readOnly ||
                              value instanceof Uint8Array
                            )
                              return;
                            setEditing({
                              row: r,
                              column: c,
                              text: value === null ? "" : String(value),
                            });
                          }}
                        >
                          {show(value).length > 160
                            ? show(value).slice(0, 160) + "…"
                            : show(value)}
                        </td>
                      ),
                    )}
                    {grid.editable && (
                      <td className="pg-db-row-actions">
                        <button
                          type="button"
                          className="pg-db-icon"
                          aria-label={"Delete row " + String(row.id)}
                          disabled={p.readOnly}
                          onClick={() =>
                            write(
                              `DELETE FROM ${quoteName(selected)} WHERE rowid = ?`,
                              [row.id],
                            )
                          }
                        >
                          <TrashIcon />
                        </button>
                      </td>
                    )}
                  </tr>
                ))}
              </tbody>
            </table>
          )}
          {grid && !grid.rows.length && !adding && (
            <p className="pg-db-empty">
              {current?.type === "view"
                ? "This view returns no rows."
                : "No rows yet."}
              {grid.editable && !p.readOnly && (
                <>
                  {" "}
                  <button
                    type="button"
                    className="pg-link"
                    onClick={() => setAdding({})}
                  >
                    Add a row
                  </button>
                </>
              )}
            </p>
          )}
        </div>
        {grid && grid.total > pageSize && (
          <div className="pg-db-pages">
            <button
              type="button"
              className="pg-chip"
              disabled={offset === 0}
              onClick={() => {
                const next = Math.max(0, offset - pageSize);
                setOffset(next);
                loadGrid(selected, tables, next);
              }}
            >
              ← Previous
            </button>
            <span>
              Page {Math.floor(offset / pageSize) + 1} of {pages}
            </span>
            <button
              type="button"
              className="pg-chip"
              disabled={offset + pageSize >= grid.total}
              onClick={() => {
                const next = offset + pageSize;
                setOffset(next);
                loadGrid(selected, tables, next);
              }}
            >
              Next →
            </button>
          </div>
        )}

        <div className="pg-db-console" aria-label="SQL console">
          <div className="pg-db-console-bar">
            <span className="pg-eyebrow">SQL</span>
            {current && (
              <>
                <button
                  type="button"
                  className="pg-db-snippet"
                  onClick={() =>
                    snippet(
                      `SELECT * FROM ${quoteName(current.name)} LIMIT 20;`,
                    )
                  }
                >
                  SELECT
                </button>
                <button
                  type="button"
                  className="pg-db-snippet"
                  onClick={() =>
                    snippet(
                      `EXPLAIN QUERY PLAN\nSELECT * FROM ${quoteName(current.name)} WHERE rowid = 1;`,
                    )
                  }
                >
                  Query plan
                </button>
              </>
            )}
            <span className="pg-db-spacer" />
            <button
              type="button"
              className="pg-chip pg-chip-strong"
              disabled={!sql.trim()}
              onClick={runConsole}
              title="Run SQL (⌘↵ / Ctrl+Enter)"
            >
              <PlayIcon /> Run SQL
            </button>
          </div>
          <div className="pg-db-console-body">
            <textarea
              ref={sqlField}
              aria-label="SQL to run against this database"
              spellCheck={false}
              autoCapitalize="off"
              autoComplete="off"
              placeholder={
                "SELECT name FROM sqlite_schema;  ⌘↵ / Ctrl+Enter runs"
              }
              value={sql}
              onChange={(e) => setSQL(e.target.value)}
              onKeyDown={(e) => {
                if ((e.metaKey || e.ctrlKey) && e.key === "Enter") {
                  e.preventDefault();
                  e.stopPropagation();
                  runConsole();
                } else if (e.key === "Tab" && !e.shiftKey) {
                  e.preventDefault();
                  const el = e.currentTarget,
                    at = el.selectionStart;
                  setSQL(sql.slice(0, at) + "  " + sql.slice(el.selectionEnd));
                  requestAnimationFrame(() =>
                    el.setSelectionRange(at + 2, at + 2),
                  );
                }
              }}
            />
            <div className="pg-db-answer" role="status">
              {!answer && (
                <p className="pg-quiet">
                  Results appear here. Changes are saved to {p.path}.
                </p>
              )}
              {answer?.error && <p className="pg-db-error">{answer.error}</p>}
              {answer && !answer.error && (
                <>
                  <p className="pg-quiet">
                    {answer.result
                      ? `${answer.result.rows.length}${answer.result.truncated ? "+" : ""} ${answer.result.rows.length === 1 ? "row" : "rows"}`
                      : `${answer.statements} ${answer.statements === 1 ? "statement" : "statements"}`}
                    {answer.changes ? ` · ${answer.changes} changed` : ""} ·{" "}
                    {(answer.ms ?? 0).toFixed(1)} ms
                  </p>
                  {answer.result && (
                    <table>
                      <thead>
                        <tr>
                          {answer.result.columns.map((c, i) => (
                            <th key={i}>{c}</th>
                          ))}
                        </tr>
                      </thead>
                      <tbody>
                        {answer.result.rows.map((row, r) => (
                          <tr key={r}>
                            {row.map((v, c) => (
                              <td
                                key={c}
                                className={
                                  v === null ? "pg-db-null" : undefined
                                }
                              >
                                {show(v).length > 160
                                  ? show(v).slice(0, 160) + "…"
                                  : show(v)}
                              </td>
                            ))}
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  )}
                </>
              )}
            </div>
          </div>
        </div>
      </section>
      <input
        ref={replace}
        type="file"
        accept=".db,.sqlite,.sqlite3,.db3,application/vnd.sqlite3,application/x-sqlite3"
        hidden
        style={{ display: "none" }}
        onChange={(e) => {
          const file = e.target.files?.[0];
          e.target.value = "";
          if (file) p.onReplace(file);
        }}
      />
    </div>
  );
}
