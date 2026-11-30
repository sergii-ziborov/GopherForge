/**
 * The browser half of `gopherforge.app/sqlite`, the database/sql driver Go
 * programs use in GopherForge. The iPhone app answers the same two imports
 * with the system SQLite (SQLiteGuestBridge.swift); here SQLite runs as
 * WebAssembly in the Go worker.
 *
 *     gopherforge_sqlite.call(request *byte, length u32) -> i32
 *     gopherforge_sqlite.read(buffer *byte, capacity u32) -> i32
 *
 * `call` takes a JSON request and returns the length of the JSON response,
 * which `read` copies into guest memory. Calls are synchronous.
 *
 * A program opens project databases by name: `app.db`, `./data/app.db` or
 * `/sandbox/app.db` (the app's spelling) all mean the project's app.db.
 * Every connection to one name shares one in-memory database (SQLite's memdb
 * VFS), seeded from the project's bytes; what the program leaves there is
 * exported when it exits.
 */
import {
  SQLiteError,
  confine,
  copyInto,
  exportBytes,
  openBytes,
  runScript,
  type DB,
  type SQLValue,
  type SQLite3,
} from "./sqlite-engine.ts";

type Wire = { n?: string; t: string; v?: string | number };
type Request = {
  op?: string;
  conn?: number;
  name?: string;
  sql?: string;
  args?: Wire[];
};
type Response = {
  error?: string;
  conn?: number;
  columns?: string[];
  types?: string[];
  rows?: Wire[][];
  changes?: number;
  lastID?: string;
};

export const guestRoot = "/sandbox";
const maximumConnections = 16,
  maximumResponseBytes = 32 * 1024 * 1024;
let namespaces = 0;

const safePath = (path: string) =>
  /^[a-zA-Z0-9_./-]{1,180}$/.test(path) &&
  path
    .split("/")
    .every(
      (p) =>
        p && ![".", "..", "__proto__", "constructor", "prototype"].includes(p),
    );

/**
 * Turns a data source name into a project path, or ":memory:". Accepts what
 * Go programs write for the common drivers, plus modernc's
 * `_pragma=name(value)` parameters, which are applied after opening.
 */
export function resolveDSN(name: string) {
  let path = name,
    query = "";
  if (path.startsWith("file:")) {
    path = path.slice(5);
    if (path.startsWith("//")) path = path.slice(2);
  }
  const mark = path.indexOf("?");
  if (mark >= 0) {
    query = path.slice(mark + 1);
    path = path.slice(0, mark);
  }
  const pragmas: string[] = [];
  let readOnly = false,
    memory = path === ":memory:" || path === "";
  for (const pair of query.split("&")) {
    const at = pair.indexOf("=");
    if (at < 0) continue;
    const decode = (s: string) => {
      try {
        return decodeURIComponent(s);
      } catch {
        return s;
      }
    };
    const key = decode(pair.slice(0, at)),
      value = decode(pair.slice(at + 1));
    if (key === "_pragma") {
      if (!/^[A-Za-z0-9_()=-]+$/.test(value))
        throw new SQLiteError(`Unsupported _pragma value ${value}.`);
      const pragma = value.replace("(", " = ").replace(")", "");
      if (
        /^(temp_store_directory|data_store_directory|writable_schema)\b/i.test(
          pragma,
        )
      )
        throw new SQLiteError("That pragma is not available here.");
      pragmas.push(pragma);
    } else if (key === "mode") {
      if (value === "ro") readOnly = true;
      if (value === "memory") memory = true;
    }
    // nolock, cache, _txlock and friends need nothing here.
  }
  if (memory) return { path: ":memory:", pragmas, readOnly: false };
  let relative: string;
  if (path.startsWith(guestRoot + "/"))
    relative = path.slice(guestRoot.length + 1);
  else if (path.startsWith("/work/")) relative = path.slice(6);
  else if (path.startsWith("/"))
    throw new SQLiteError(
      `Only project databases can be opened; ${path} is outside ${guestRoot}.`,
    );
  else relative = path.startsWith("./") ? path.slice(2) : path;
  if (!safePath(relative))
    throw new SQLiteError(
      `${name} is not a database path in the project. Use letters, digits, '.', '-', '_' and '/'.`,
    );
  return { path: relative, pragmas, readOnly };
}

export function wire(value: SQLValue): Wire {
  if (value === null) return { t: "n" };
  if (typeof value === "bigint") return { t: "i", v: value.toString() };
  if (typeof value === "number") return { t: "f", v: value };
  if (typeof value === "string") return { t: "s", v: value };
  let text = "";
  for (let i = 0; i < value.length; i += 8192)
    text += String.fromCharCode(...value.subarray(i, i + 8192));
  return { t: "b", v: btoa(text) };
}

export function unwire(argument: Wire): SQLValue {
  const { t, v } = argument;
  if (t === "n") return null;
  if (t === "i" && typeof v === "string" && /^-?\d{1,19}$/.test(v))
    return BigInt.asIntN(64, BigInt(v));
  if (t === "f" && typeof v === "number") return v;
  if (t === "s" && typeof v === "string") return v;
  if (t === "b" && typeof v === "string") {
    const raw = atob(v),
      bytes = new Uint8Array(raw.length);
    for (let i = 0; i < raw.length; i++) bytes[i] = raw.charCodeAt(i);
    return bytes;
  }
  throw new SQLiteError(
    "The driver sent a value this bridge does not understand.",
  );
}

/**
 * Whether two database images hold the same pages. Copying a database bumps
 * its header's change counter (bytes 24-27) and version-valid-for number
 * (92-95) even when nothing else changed, so those are not compared.
 */
export function sameContent(a: Uint8Array, b: Uint8Array) {
  if (a.length !== b.length) return false;
  for (let i = 0; i < a.length; i++)
    if (a[i] !== b[i] && !(i >= 24 && i < 28) && !(i >= 92 && i < 96))
      return false;
  return true;
}

export class GoSQLiteBridge {
  private sqlite3: SQLite3;
  private databases: Record<string, Uint8Array>;
  private occupied: (path: string) => string | null;
  private namespace = "gf" + ++namespaces;
  /** One connection per project database holds it while the program runs. */
  private anchors = new Map<string, DB>();
  private connections = new Map<number, DB>();
  private nextID = 1;

  /**
   * `occupied` says why a path cannot be a database (a source file is
   * there), or null.
   */
  constructor(
    sqlite3: SQLite3,
    databases: Record<string, Uint8Array>,
    occupied: (path: string) => string | null = () => null,
  ) {
    this.sqlite3 = sqlite3;
    this.databases = databases;
    this.occupied = occupied;
  }

  call(text: string): string {
    let response: Response;
    try {
      response = this.handle(JSON.parse(text) as Request);
    } catch (e) {
      response = { error: e instanceof Error ? e.message : String(e) };
    }
    const encoded = JSON.stringify(response);
    return encoded.length > maximumResponseBytes
      ? JSON.stringify({
          error:
            "The result is larger than 32 MB. Add a LIMIT, or select fewer columns.",
        })
      : encoded;
  }

  /** Host imports for WebAssembly.instantiate; `memory` is read on each call. */
  imports(memory: () => WebAssembly.Memory) {
    const encoder = new TextEncoder(),
      decoder = new TextDecoder();
    let pending = new Uint8Array();
    const view = (pointer: number, length: number) => {
      const buffer = memory().buffer;
      pointer >>>= 0;
      length >>>= 0;
      if (pointer > buffer.byteLength || length > buffer.byteLength - pointer)
        throw new Error("Invalid SQLite request memory range");
      return new Uint8Array(buffer, pointer, length);
    };
    return {
      call: (pointer: number, length: number) => {
        if (length >>> 0 > 64 * 1024 * 1024)
          throw new Error("SQLite request is too large");
        pending = encoder.encode(
          this.call(decoder.decode(view(pointer, length))),
        );
        return pending.length;
      },
      read: (pointer: number, capacity: number) => {
        const count = Math.min(capacity >>> 0, pending.length);
        view(pointer, count).set(pending.subarray(0, count));
        pending = new Uint8Array();
        return count;
      },
    };
  }

  private uri(path: string) {
    return `file:/${this.namespace}/${path}?vfs=memdb`;
  }

  private anchor(path: string, readOnly: boolean) {
    let anchor = this.anchors.get(path);
    if (anchor) return anchor;
    const reason = this.occupied(path);
    if (reason) throw new SQLiteError(reason);
    const existing = this.databases[path];
    if (!existing && readOnly)
      throw new SQLiteError(
        `unable to open database file: ${path} does not exist`,
      );
    if (!existing && Object.keys(this.databases).length + this.created() >= 16)
      throw new SQLiteError("A project can keep at most 16 databases.");
    anchor = new this.sqlite3.oo1.DB({ filename: this.uri(path), flags: "c" });
    try {
      if (existing?.length) {
        const source = openBytes(this.sqlite3, existing);
        try {
          copyInto(this.sqlite3, source, anchor);
        } finally {
          source.close();
        }
      }
    } catch (e) {
      anchor.close();
      throw e;
    }
    this.anchors.set(path, anchor);
    return anchor;
  }

  private created() {
    return [...this.anchors.keys()].filter((p) => !this.databases[p]).length;
  }

  private handle(request: Request): Response {
    switch (request.op) {
      case "open": {
        if (this.connections.size >= maximumConnections)
          throw new SQLiteError(
            "Too many open SQLite connections; close some (db.SetMaxOpenConns helps).",
          );
        const { path, pragmas, readOnly } = resolveDSN(request.name ?? "");
        let db: DB;
        if (path === ":memory:")
          db = new this.sqlite3.oo1.DB({ filename: ":memory:", flags: "c" });
        else {
          this.anchor(path, readOnly);
          db = new this.sqlite3.oo1.DB({
            filename: this.uri(path),
            flags: "c",
          });
        }
        try {
          confine(this.sqlite3, db);
          if (readOnly) db.exec("PRAGMA query_only = 1");
          for (const pragma of pragmas) db.exec("PRAGMA " + pragma);
        } catch (e) {
          db.close();
          throw e;
        }
        const id = this.nextID++;
        this.connections.set(id, db);
        return { conn: id };
      }
      case "close": {
        if (request.conn !== undefined) {
          this.connections.get(request.conn)?.close();
          this.connections.delete(request.conn);
        }
        return {};
      }
      case "exec":
      case "query": {
        const db = this.connections.get(request.conn ?? -1);
        if (!db) throw new SQLiteError("The connection is closed.");
        const args = (request.args ?? []).map((a) => ({
          name: a.n || undefined,
          value: unwire(a),
        }));
        const results = runScript(
          this.sqlite3,
          db,
          request.sql ?? "",
          args,
          1_000_000,
        );
        const last = results.at(-1);
        if (request.op === "exec")
          return {
            changes: last?.changes ?? 0,
            lastID: String(last?.lastID ?? 0),
          };
        // A query answers with the last statement that returned columns.
        const answer =
          [...results].reverse().find((r) => r.columns.length) ?? last;
        return {
          columns: answer?.columns ?? [],
          types: answer?.types ?? [],
          rows: (answer?.rows ?? []).map((row) => row.map(wire)),
        };
      }
      default:
        throw new SQLiteError(`Unknown request ${request.op}.`);
    }
  }

  /**
   * The databases the program changed or created, as bytes. Call after the
   * program exits; it closes everything.
   */
  finish(): Record<string, Uint8Array> {
    for (const db of this.connections.values()) db.close();
    this.connections.clear();
    const changed: Record<string, Uint8Array> = {};
    for (const [path, anchor] of this.anchors) {
      const bytes = exportBytes(this.sqlite3, anchor);
      anchor.close();
      const before = this.databases[path];
      if (!before || !sameContent(before, bytes)) changed[path] = bytes;
    }
    this.anchors.clear();
    return changed;
  }
}
