/**
 * SQLite compiled to WebAssembly (the official @sqlite.org/sqlite-wasm build),
 * loaded on first use from /sqlite. It serves the Playground in two places:
 * the database editor on the page, and the Go worker, where it answers the
 * gopherforge.app/sqlite driver (see sqlite-bridge.ts).
 *
 * Databases live in memory. A project database is a byte array: it is
 * deserialized to open it and exported again after a change.
 */
export const sqliteAssets = {
  version: "3.54.1",
  module: "/sqlite/3.54.1/sqlite3.mjs",
  wasm: "/sqlite/3.54.1/sqlite3.wasm",
  wasmBytes: 879084,
  wasmSHA256:
    "b8a92a19f441a90ff2339fe988fbe317c4adf3ed844096f12aee04aa72d58257",
};

/** The largest database the Playground keeps: 32 MiB. */
export const maximumDatabaseBytes = 32 * 1024 * 1024;

export type SQLValue = null | bigint | number | string | Uint8Array;

/* The parts of the sqlite-wasm API used here; it ships its own .d.mts, but
   the build is loaded at run time rather than bundled. */
type Pointer = number;
export type DB = {
  pointer: Pointer;
  exec(sql: string): void;
  selectValue(sql: string): unknown;
  close(): void;
};
type Capi = {
  [name: string]: unknown;
  SQLITE_OK: number;
  SQLITE_ROW: number;
  SQLITE_DONE: number;
  SQLITE_INTEGER: number;
  SQLITE_FLOAT: number;
  SQLITE_TEXT: number;
  SQLITE_BLOB: number;
  SQLITE_NULL: number;
  SQLITE_DENY: number;
  SQLITE_ATTACH: number;
  SQLITE_DETACH: number;
  SQLITE_PRAGMA: number;
  SQLITE_LIMIT_ATTACHED: number;
  SQLITE_LIMIT_LENGTH: number;
  SQLITE_LIMIT_SQL_LENGTH: number;
  SQLITE_DESERIALIZE_FREEONCLOSE: number;
  SQLITE_DESERIALIZE_RESIZEABLE: number;
  sqlite3_js_db_export(db: Pointer): Uint8Array;
  sqlite3_deserialize(
    db: Pointer,
    schema: string,
    data: Pointer,
    size: number,
    capacity: number,
    flags: number,
  ): number;
  sqlite3_backup_init(
    dest: Pointer,
    destName: string,
    source: Pointer,
    sourceName: string,
  ): Pointer;
  sqlite3_backup_step(backup: Pointer, pages: number): number;
  sqlite3_backup_finish(backup: Pointer): number;
  sqlite3_limit(db: Pointer, id: number, value: number): number;
  sqlite3_set_authorizer(
    db: Pointer,
    callback:
      | ((
          user: Pointer,
          action: number,
          first: string | null,
          second: string | null,
          database: string | null,
          trigger: string | null,
        ) => number)
      | null,
    user: Pointer,
  ): number;
  sqlite3_prepare_v3(
    db: Pointer,
    sql: Pointer,
    bytes: number,
    flags: number,
    statement: Pointer,
    tail: Pointer,
  ): number;
  sqlite3_finalize(statement: Pointer): number;
  sqlite3_step(statement: Pointer): number;
  sqlite3_reset(statement: Pointer): number;
  sqlite3_bind_parameter_count(statement: Pointer): number;
  sqlite3_bind_parameter_name(statement: Pointer, index: number): string | null;
  sqlite3_bind_null(statement: Pointer, index: number): number | undefined;
  sqlite3_bind_int64(statement: Pointer, index: number, value: bigint): number;
  sqlite3_bind_double(statement: Pointer, index: number, value: number): number;
  sqlite3_bind_text(
    statement: Pointer,
    index: number,
    value: Pointer,
    bytes: number,
    destructor: number,
  ): number;
  sqlite3_bind_zeroblob(
    statement: Pointer,
    index: number,
    bytes: number,
  ): number;
  sqlite3_bind_blob(
    statement: Pointer,
    index: number,
    value: Uint8Array,
    bytes: number,
    destructor: number,
  ): number;
  sqlite3_column_count(statement: Pointer): number;
  sqlite3_column_name(statement: Pointer, column: number): string;
  sqlite3_column_decltype(statement: Pointer, column: number): string | null;
  sqlite3_column_type(statement: Pointer, column: number): number;
  sqlite3_column_int64(statement: Pointer, column: number): bigint;
  sqlite3_column_double(statement: Pointer, column: number): number;
  sqlite3_column_text(statement: Pointer, column: number): string | null;
  sqlite3_column_blob(statement: Pointer, column: number): Pointer;
  sqlite3_column_bytes(statement: Pointer, column: number): number;
  sqlite3_stmt_readonly(statement: Pointer): number;
  sqlite3_changes64(db: Pointer): bigint;
  sqlite3_last_insert_rowid(db: Pointer): bigint;
  sqlite3_errmsg(db: Pointer): string;
  sqlite3_get_autocommit(db: Pointer): number;
  SQLITE_WASM_DEALLOC: number;
};
type Wasm = {
  allocFromTypedArray(bytes: Uint8Array): Pointer;
  allocCString(text: string, withLength: true): [Pointer, number];
  scopedAllocPush(): unknown;
  scopedAllocPop(state: unknown): void;
  scopedAlloc(bytes: number): Pointer;
  ptr: { size: number };
  heap8u(): Uint8Array;
  pokePtr(pointer: Pointer, value: Pointer): void;
  peekPtr(pointer: Pointer): Pointer;
};
export type SQLite3 = {
  version: { libVersion: string };
  capi: Capi;
  wasm: Wasm;
  oo1: {
    DB: new (options: string | { filename: string; flags: string }) => DB;
  };
};
type Init = (options: Record<string, unknown>) => Promise<SQLite3>;

let loading: Promise<SQLite3> | null = null;

async function sha256(bytes: Uint8Array) {
  return Array.from(
    new Uint8Array(
      await crypto.subtle.digest("SHA-256", new Uint8Array(bytes)),
    ),
    (v) => v.toString(16).padStart(2, "0"),
  ).join("");
}

/**
 * Starts SQLite once per page or worker. `source` replaces the network for
 * tests, which read the same files from public/.
 */
export function loadSQLite(source?: {
  init: Init;
  wasm: Uint8Array;
}): Promise<SQLite3> {
  loading ??= (async () => {
    let init: Init, wasm: Uint8Array;
    if (source) ({ init, wasm } = source);
    else {
      const url = sqliteAssets.module;
      const [loaded, response] = await Promise.all([
        import(/* webpackIgnore: true */ url) as Promise<{ default: Init }>,
        fetch(sqliteAssets.wasm, { credentials: "omit" }),
      ]);
      if (!response.ok)
        throw new Error(
          "SQLite could not be downloaded. Connect once, then retry.",
        );
      wasm = new Uint8Array(await response.arrayBuffer());
      if (
        wasm.length !== sqliteAssets.wasmBytes ||
        (await sha256(wasm)) !== sqliteAssets.wasmSHA256
      )
        throw new Error("SQLite failed its SHA-256 check. Reload the page.");
      init = loaded.default;
    }
    const scope = globalThis as Record<string, unknown>;
    // Quiet the build's notes about persistent storage, which is not used:
    // databases here are in memory and saved by the Playground itself.
    scope.sqlite3ApiConfig = {
      warn: () => {},
      log: () => {},
      debug: () => {},
      error: console.error.bind(console),
    };
    // In a worker the build would also install an OPFS file system. Hiding
    // the API while it starts keeps programs to in-memory databases.
    const hidden = scope.FileSystemHandle;
    if (hidden) scope.FileSystemHandle = undefined;
    try {
      return await init({
        print: () => {},
        printErr: () => {},
        instantiateWasm(
          imports: WebAssembly.Imports,
          done: (
            instance: WebAssembly.Instance,
            module: WebAssembly.Module,
          ) => void,
        ) {
          void WebAssembly.instantiate(new Uint8Array(wasm), imports).then(
            (result: WebAssembly.WebAssemblyInstantiatedSource) =>
              done(result.instance, result.module),
          );
          return {};
        },
      });
    } finally {
      if (hidden) scope.FileSystemHandle = hidden;
    }
  })();
  loading.catch(() => {
    loading = null;
  });
  return loading;
}

export class SQLiteError extends Error {}

/** Opens a private in-memory database holding `bytes` (empty: a new one). */
export function openBytes(sqlite3: SQLite3, bytes?: Uint8Array): DB {
  const db = new sqlite3.oo1.DB({ filename: ":memory:", flags: "c" });
  if (bytes?.length) load(sqlite3, db, bytes);
  return db;
}

/** Replaces the main database of `db` with a copy of `bytes`. */
export function load(sqlite3: SQLite3, db: DB, bytes: Uint8Array) {
  const { capi, wasm } = sqlite3;
  if (bytes.length > maximumDatabaseBytes)
    throw new SQLiteError("Databases here can be at most 32 MiB.");
  if (!bytes.length) return;
  const pointer = wasm.allocFromTypedArray(bytes);
  const rc = capi.sqlite3_deserialize(
    db.pointer,
    "main",
    pointer,
    bytes.length,
    bytes.length,
    capi.SQLITE_DESERIALIZE_FREEONCLOSE | capi.SQLITE_DESERIALIZE_RESIZEABLE,
  );
  if (rc !== capi.SQLITE_OK)
    throw new SQLiteError("This file is not a SQLite database.");
  try {
    db.selectValue("SELECT count(*) FROM sqlite_schema");
  } catch {
    throw new SQLiteError("This file is not a SQLite database.");
  }
}

/** Copies every page of `source` into `target`, as the backup API does. */
export function copyInto(sqlite3: SQLite3, source: DB, target: DB) {
  const { capi } = sqlite3;
  const backup = capi.sqlite3_backup_init(
    target.pointer,
    "main",
    source.pointer,
    "main",
  );
  if (!backup) throw new SQLiteError(capi.sqlite3_errmsg(target.pointer));
  capi.sqlite3_backup_step(backup, -1);
  const rc = capi.sqlite3_backup_finish(backup);
  if (rc !== capi.SQLITE_OK)
    throw new SQLiteError(capi.sqlite3_errmsg(target.pointer));
}

export function exportBytes(sqlite3: SQLite3, db: DB): Uint8Array {
  return new Uint8Array(sqlite3.capi.sqlite3_js_db_export(db.pointer));
}

/**
 * Closes what a program could use to reach past its database: no ATTACH
 * (also how VACUUM INTO writes another file), no directory pragmas, no
 * hand-edited schema, and a size ceiling. The app's bridge does the same.
 */
export function confine(sqlite3: SQLite3, db: DB) {
  const { capi } = sqlite3;
  capi.sqlite3_limit(db.pointer, capi.SQLITE_LIMIT_ATTACHED, 0);
  capi.sqlite3_limit(db.pointer, capi.SQLITE_LIMIT_LENGTH, 64 * 1024 * 1024);
  capi.sqlite3_limit(db.pointer, capi.SQLITE_LIMIT_SQL_LENGTH, 8 * 1024 * 1024);
  const refused = new Set([
    "temp_store_directory",
    "data_store_directory",
    "writable_schema",
  ]);
  capi.sqlite3_set_authorizer(
    db.pointer,
    (_user, action, first) =>
      action === capi.SQLITE_ATTACH ||
      action === capi.SQLITE_DETACH ||
      (action === capi.SQLITE_PRAGMA &&
        refused.has((first ?? "").toLowerCase()))
        ? capi.SQLITE_DENY
        : capi.SQLITE_OK,
    0,
  );
  const pageSize = Number(db.selectValue("PRAGMA page_size")) || 4096;
  db.exec(
    `PRAGMA max_page_count = ${Math.max(1, Math.floor(maximumDatabaseBytes / pageSize))}`,
  );
  db.exec("PRAGMA trusted_schema = OFF");
}

export type ScriptResult = {
  columns: string[];
  types: string[];
  rows: SQLValue[][];
  changes: number;
  lastID: bigint;
  truncated: boolean;
  readOnly: boolean;
};
export type Argument = { name?: string; value: SQLValue };

/**
 * Runs every statement in `sql`, like the app's SQLiteConnection: positional
 * arguments are used in order across the statements, named ones (`:n`,
 * `@n`, `$n`) wherever that name appears.
 */
export function runScript(
  sqlite3: SQLite3,
  db: DB,
  sql: string,
  args: Argument[] = [],
  rowLimit = 10_000,
): ScriptResult[] {
  const { capi, wasm } = sqlite3;
  const positional = args.filter((a) => a.name === undefined || a.name === "");
  const named = new Map(
    args.filter((a) => a.name).map((a) => [a.name!, a.value] as const),
  );
  let next = 0;
  const encoded = new TextEncoder().encode(sql);
  const results: ScriptResult[] = [];
  const scope = wasm.scopedAllocPush();
  try {
    const block = wasm.scopedAlloc(2 * wasm.ptr.size + encoded.length + 1);
    const statementSlot = block,
      tailSlot = block + wasm.ptr.size,
      start = block + 2 * wasm.ptr.size,
      end = start + encoded.length;
    wasm.heap8u().set(encoded, start);
    wasm.heap8u()[end] = 0;
    let cursor = start;
    while (cursor < end) {
      wasm.pokePtr(statementSlot, 0);
      wasm.pokePtr(tailSlot, 0);
      const rc = capi.sqlite3_prepare_v3(
        db.pointer,
        cursor,
        end - cursor,
        0,
        statementSlot,
        tailSlot,
      );
      if (rc !== capi.SQLITE_OK)
        throw new SQLiteError(capi.sqlite3_errmsg(db.pointer));
      const statement = wasm.peekPtr(statementSlot);
      cursor = wasm.peekPtr(tailSlot) || end;
      if (!statement) continue; // whitespace or a comment
      try {
        const count = capi.sqlite3_bind_parameter_count(statement);
        for (let index = 1; index <= count; index++) {
          const raw = capi.sqlite3_bind_parameter_name(statement, index);
          let value: SQLValue;
          if (raw) {
            const name = raw.slice(1);
            if (named.has(name)) value = named.get(name)!;
            else if (/^\d+$/.test(name) && next < positional.length)
              value = positional[next++].value; // ?NNN
            else
              throw new SQLiteError(`No value was given for parameter ${raw}.`);
          } else if (next < positional.length) value = positional[next++].value;
          else
            throw new SQLiteError(
              `The statement expects ${count} arguments and fewer were given.`,
            );
          bind(sqlite3, statement, index, value);
        }
        results.push(step(sqlite3, db, statement, rowLimit));
      } finally {
        capi.sqlite3_finalize(statement);
      }
    }
  } finally {
    wasm.scopedAllocPop(scope);
  }
  return results;
}

function bind(
  sqlite3: SQLite3,
  statement: Pointer,
  index: number,
  value: SQLValue,
) {
  const { capi, wasm } = sqlite3;
  let rc: number;
  // This build declares sqlite3_bind_null as returning nothing.
  if (value === null)
    rc = capi.sqlite3_bind_null(statement, index) ?? capi.SQLITE_OK;
  else if (typeof value === "bigint")
    rc = capi.sqlite3_bind_int64(statement, index, value);
  else if (typeof value === "number")
    rc = capi.sqlite3_bind_double(statement, index, value);
  else if (typeof value === "string") {
    // The wrapper's own string path trips over a typo in 3.54.1, so the
    // text is copied into SQLite's heap here and SQLite frees it.
    const [pointer, size] = wasm.allocCString(value, true);
    rc = capi.sqlite3_bind_text(
      statement,
      index,
      pointer,
      size,
      capi.SQLITE_WASM_DEALLOC,
    );
  } else if (!value.length)
    rc = capi.sqlite3_bind_zeroblob(statement, index, 0);
  else
    rc = capi.sqlite3_bind_blob(
      statement,
      index,
      value,
      value.length,
      capi.SQLITE_WASM_DEALLOC,
    );
  if (rc !== capi.SQLITE_OK)
    throw new SQLiteError("Could not bind parameter " + index + ".");
}

function step(sqlite3: SQLite3, db: DB, statement: Pointer, rowLimit: number) {
  const { capi, wasm } = sqlite3;
  const result: ScriptResult = {
    columns: [],
    types: [],
    rows: [],
    changes: 0,
    lastID: BigInt(0),
    truncated: false,
    readOnly: capi.sqlite3_stmt_readonly(statement) !== 0,
  };
  const count = capi.sqlite3_column_count(statement);
  for (let column = 0; column < count; column++) {
    result.columns.push(capi.sqlite3_column_name(statement, column));
    result.types.push(capi.sqlite3_column_decltype(statement, column) ?? "");
  }
  for (;;) {
    const rc = capi.sqlite3_step(statement);
    if (rc === capi.SQLITE_DONE) break;
    if (rc !== capi.SQLITE_ROW)
      throw new SQLiteError(capi.sqlite3_errmsg(db.pointer));
    if (result.rows.length >= rowLimit) {
      result.truncated = true;
      break;
    }
    const row: SQLValue[] = [];
    for (let column = 0; column < count; column++) {
      const type = capi.sqlite3_column_type(statement, column);
      if (type === capi.SQLITE_INTEGER)
        row.push(BigInt(capi.sqlite3_column_int64(statement, column)));
      else if (type === capi.SQLITE_FLOAT)
        row.push(capi.sqlite3_column_double(statement, column));
      else if (type === capi.SQLITE_TEXT)
        row.push(capi.sqlite3_column_text(statement, column) ?? "");
      else if (type === capi.SQLITE_BLOB) {
        const pointer = capi.sqlite3_column_blob(statement, column),
          size = capi.sqlite3_column_bytes(statement, column);
        row.push(
          pointer
            ? wasm.heap8u().slice(pointer, pointer + size)
            : new Uint8Array(),
        );
      } else row.push(null);
    }
    result.rows.push(row);
  }
  result.changes = Number(capi.sqlite3_changes64(db.pointer));
  result.lastID = BigInt(capi.sqlite3_last_insert_rowid(db.pointer));
  return result;
}

/** Double-quotes an identifier for SQL. */
export const quoteName = (name: string) =>
  '"' + name.replaceAll('"', '""') + '"';
