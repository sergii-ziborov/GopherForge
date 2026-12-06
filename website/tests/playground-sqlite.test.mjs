import test from "node:test";
import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { existsSync } from "node:fs";
import { execFileSync } from "node:child_process";
import { strFromU8, unzipSync } from "fflate";
import {
  loadSQLite,
  openBytes,
  exportBytes,
  runScript,
  sqliteAssets,
} from "../src/lib/sqlite-engine.ts";
import {
  GoSQLiteBridge,
  resolveDSN,
  sameContent,
  unwire,
  wire,
} from "../src/lib/sqlite-bridge.ts";
import {
  addSQLiteDriver,
  databaseConflict,
  databaseCopyName,
  hasSQLiteDriver,
  isSQLiteFile,
  moveDatabases,
  newDatabaseName,
} from "../src/lib/playground-sqlite.ts";
import {
  exportSource,
  importArchive,
  validateSource,
} from "../src/lib/playground-files.ts";

const site = new URL("../", import.meta.url);
const catalog = JSON.parse(
  await readFile(
    new URL("src/content/playground-templates.json", site),
    "utf8",
  ),
);
const driver = catalog.sqlite;
const wasm = await readFile(new URL("public" + sqliteAssets.wasm, site));
const { default: init } = await import(
  new URL("public" + sqliteAssets.module, site).href
);
const sqlite3 = await loadSQLite({ init, wasm });

/** A bridge with a helper that sends one request and parses the reply. */
function bridge(databases = {}, occupied) {
  const b = new GoSQLiteBridge(sqlite3, databases, occupied);
  return { b, call: (request) => JSON.parse(b.call(JSON.stringify(request))) };
}

test("the vendored SQLite build is the one the page checks", async () => {
  const { createHash } = await import("node:crypto");
  assert.equal(wasm.length, sqliteAssets.wasmBytes);
  assert.equal(
    createHash("sha256").update(wasm).digest("hex"),
    sqliteAssets.wasmSHA256,
  );
  assert.equal(sqlite3.version.libVersion, sqliteAssets.version);
});

test("data source names resolve to project databases, as in the app", () => {
  assert.deepEqual(resolveDSN("app.db"), {
    path: "app.db",
    pragmas: [],
    readOnly: false,
  });
  assert.equal(resolveDSN("/sandbox/data/app.db").path, "data/app.db");
  assert.equal(resolveDSN("./app.db").path, "app.db");
  assert.equal(resolveDSN("file:app.db?mode=ro").readOnly, true);
  assert.equal(resolveDSN(":memory:").path, ":memory:");
  assert.equal(resolveDSN("file::memory:?cache=shared").path, ":memory:");
  assert.deepEqual(
    resolveDSN(
      "/sandbox/t.db?_pragma=foreign_keys(1)&_pragma=busy_timeout(3000)",
    ).pragmas,
    ["foreign_keys = 1", "busy_timeout = 3000"],
  );
  assert.throws(() => resolveDSN("/etc/passwd"), /outside \/sandbox/);
  assert.throws(() => resolveDSN("../up.db"), /not a database path/);
  assert.throws(
    () => resolveDSN("a.db?_pragma=temp_store_directory('/x')"),
    /Unsupported|not available/,
  );
  assert.throws(
    () => resolveDSN("a.db?_pragma=writable_schema(1)"),
    /not available/,
  );
});

test("values cross the bridge exactly, 64-bit integers included", () => {
  for (const value of [
    null,
    9223372036854775807n,
    -1n,
    1.5,
    "héllo",
    new Uint8Array([0, 255]),
  ])
    assert.deepEqual(unwire(JSON.parse(JSON.stringify(wire(value)))), value);
  assert.throws(() => unwire({ t: "i", v: "12x" }), /does not understand/);
});

test("a program's database is shared by its connections and kept after it exits", () => {
  const { b, call } = bridge({}, (p) =>
    p === "main.go" ? "main.go is a source file" : null,
  );
  const one = call({
    op: "open",
    name: "/sandbox/tasks.db?_pragma=foreign_keys(1)",
  }).conn;
  assert.deepEqual(
    call({
      op: "exec",
      conn: one,
      sql: "CREATE TABLE t(id INTEGER PRIMARY KEY, title TEXT, at DATETIME); INSERT INTO t(title, at) VALUES (?, ?), (:name, ?)",
      args: [
        wire("a"),
        wire("2026-11-30 10:00:00"),
        { n: "name", ...wire("b") },
        wire(null),
      ],
    }),
    { changes: 2, lastID: "2" },
  );
  const two = call({ op: "open", name: "tasks.db" }).conn;
  const rows = call({
    op: "query",
    conn: two,
    sql: "SELECT title, at FROM t ORDER BY id",
  });
  assert.deepEqual(rows.columns, ["title", "at"]);
  assert.deepEqual(rows.types, ["TEXT", "DATETIME"]);
  assert.deepEqual(
    rows.rows.map((r) => r.map(unwire)),
    [
      ["a", "2026-11-30 10:00:00"],
      ["b", null],
    ],
  );
  assert.match(call({ op: "open", name: "main.go" }).error, /source file/);
  assert.match(
    call({ op: "open", name: "file:missing.db?mode=ro" }).error,
    /does not exist/,
  );
  const changed = b.finish();
  assert.deepEqual(Object.keys(changed), ["tasks.db"]);
  assert.ok(isSQLiteFile(changed["tasks.db"]));

  // The next run starts from those bytes; reading alone changes nothing.
  const next = bridge(changed);
  const conn = next.call({ op: "open", name: "tasks.db" }).conn;
  assert.equal(
    unwire(
      next.call({ op: "query", conn, sql: "SELECT count(*) FROM t" })
        .rows[0][0],
    ),
    2n,
  );
  assert.deepEqual(next.b.finish(), {});
});

test("programs cannot attach other files or edit the schema by hand", () => {
  const { b, call } = bridge();
  const conn = call({ op: "open", name: "x.db" }).conn;
  assert.match(
    call({ op: "exec", conn, sql: "ATTACH 'y.db' AS y" }).error,
    /authoriz|too many/,
  );
  assert.match(
    call({ op: "exec", conn, sql: "VACUUM INTO 'z.db'" }).error,
    /authoriz|too many/,
  );
  assert.match(
    call({ op: "exec", conn, sql: "PRAGMA writable_schema = 1" }).error,
    /authoriz/,
  );
  const memory = call({ op: "open", name: ":memory:" }).conn;
  assert.deepEqual(
    call({ op: "query", conn: memory, sql: "SELECT 1 AS one" }).rows,
    [[wire(1n)]],
  );
  b.finish();
});

test("SQLite has the features the course uses: STRICT, JSON, FTS5, RETURNING", () => {
  const db = openBytes(sqlite3);
  const last = (sql) => runScript(sqlite3, db, sql).at(-1);
  last("CREATE TABLE n(id INTEGER PRIMARY KEY, body TEXT NOT NULL) STRICT");
  assert.throws(
    () => last("INSERT INTO n(id, body) VALUES ('x', 'y')"),
    /datatype mismatch/,
  );
  assert.throws(
    () => last("INSERT INTO n(body) VALUES (NULL)"),
    /NOT NULL constraint failed: n\.body/,
  );
  assert.deepEqual(
    last("INSERT INTO n(body) VALUES ('hello world') RETURNING id").rows,
    [[1n]],
  );
  assert.deepEqual(last(`SELECT json_extract('{"a":3}', '$.a')`).rows, [[3n]]);
  last(
    "CREATE VIRTUAL TABLE f USING fts5(body); INSERT INTO f VALUES ('hello world')",
  );
  assert.deepEqual(last("SELECT count(*) FROM f WHERE f MATCH 'hello'").rows, [
    [1n],
  ]);
  const copy = openBytes(sqlite3, exportBytes(sqlite3, db));
  assert.deepEqual(runScript(sqlite3, copy, "SELECT body FROM n").at(-1).rows, [
    ["hello world"],
  ]);
  assert.ok(sameContent(exportBytes(sqlite3, db), exportBytes(sqlite3, db)));
});

test("database names, conflicts, moves and copies", () => {
  assert.equal(newDatabaseName("app"), "app.db");
  assert.equal(newDatabaseName("data/notes.sqlite"), "data/notes.sqlite");
  assert.throws(() => newDatabaseName("notes.txt"), /\.db, \.sqlite/);
  assert.throws(() => newDatabaseName("  "), /Type a database name/);
  const files = { "main.go": "package main", "data/x.go": "package data" };
  assert.equal(databaseConflict(files, {}, [], "app.db"), null);
  assert.match(
    databaseConflict(files, { "app.db": 1 }, [], "app.db"),
    /already exists/,
  );
  assert.match(databaseConflict(files, {}, [], "data"), /is a folder/);
  assert.match(
    databaseConflict(files, {}, [], "main.go/a.db"),
    /cannot share a name/,
  );
  assert.deepEqual(
    moveDatabases({ "data/a.db": 1, "b.db": 2 }, "data", "store"),
    { "store/a.db": 1, "b.db": 2 },
  );
  assert.equal(
    databaseCopyName((p) => p === "app_copy.db", "app.db"),
    "app_copy2.db",
  );
});

test("adding the driver vendors it and requires it, once", () => {
  const blank = {
    "go.mod": "module playground\n\ngo 1.27.1\n",
    "main.go": "package main\n",
  };
  const added = addSQLiteDriver(blank, driver);
  assert.ok(hasSQLiteDriver(added, driver));
  assert.equal(
    added["go.mod"],
    "module playground\n\ngo 1.27.1\n\nrequire gopherforge.app/sqlite v0.0.0-gopherforge\n",
  );
  assert.equal(added["vendor/modules.txt"], driver.modulesStanza);
  assert.deepEqual(addSQLiteDriver(added, driver), added);
  validateSource(added);
  // Into an existing require block, beside another vendored module.
  const gin = catalog.templates.find((t) => t.id === "gin-api").files;
  const both = addSQLiteDriver(
    {
      ...gin,
      "go.mod":
        "module x\n\ngo 1.24\n\nrequire (\n\tgithub.com/gin-gonic/gin v0.0.0-gopherforge-preview\n)\n",
    },
    driver,
  );
  assert.match(
    both["go.mod"],
    /require \(\n\tgopherforge\.app\/sqlite v0\.0\.0-gopherforge\n\tgithub\.com\/gin-gonic\/gin/,
  );
  assert.match(
    both["vendor/modules.txt"],
    /gin-gonic\/gin[\s\S]*# gopherforge\.app\/sqlite/,
  );
  assert.equal(
    addSQLiteDriver({ "main.go": "package main\n" }, driver)["go.mod"].split(
      "\n",
    )[0],
    "module playground",
  );
});

test("a ZIP export carries databases and imports them back", () => {
  const db = openBytes(sqlite3);
  runScript(sqlite3, db, "CREATE TABLE t(x); INSERT INTO t VALUES (42)");
  const bytes = exportBytes(sqlite3, db);
  const files = {
    "go.mod": "module playground\n",
    "main.go": "package main\n",
  };
  const zip = exportSource(files, { "data/app.db": bytes });
  assert.equal(strFromU8(unzipSync(zip)["main.go"]), "package main\n");
  const back = importArchive(zip, "project.zip");
  assert.deepEqual(back.files, files);
  assert.deepEqual(Object.keys(back.databases), ["data/app.db"]);
  assert.deepEqual(
    runScript(
      sqlite3,
      openBytes(sqlite3, back.databases["data/app.db"]),
      "SELECT x FROM t",
    ).at(-1).rows,
    [[42n]],
  );
});

test("every Playground template is a valid project, copied from the app's catalog", () => {
  assert.equal(catalog.templates.length, 12);
  for (const t of catalog.templates) {
    validateSource(t.files);
    assert.ok(Object.hasOwn(t.files, t.entry), t.id + " has its entry file");
    assert.ok(
      Object.values(t.files).every((s) => s.endsWith("\n")),
      t.id + " ends files with a newline",
    );
  }
  const gin = catalog.templates.find((t) => t.id === "gin-api");
  assert.match(
    gin.files["go.mod"],
    /require github\.com\/gin-gonic\/gin v0\.0\.0-gopherforge-preview/,
  );
  const sqlite = catalog.templates.find((t) => t.id === "sqlite-app");
  assert.ok(hasSQLiteDriver(sqlite.files, driver));
  const drone = catalog.templates.find((t) => t.id === "drone-flight");
  assert.equal(drone.dependency, "drone");
  assert.match(drone.files["go.mod"], /gopherforge\.app\/drone v0\.0\.0-gopherforge/);
  assert.ok(drone.files["vendor/gopherforge.app/drone/drone.go"].includes("package drone"));
  if (existsSync(new URL("../GopherForge/Projects/Templates", site)))
    execFileSync(
      "python3",
      ["scripts/sync-playground-templates.py", "--check"],
      {
        cwd: new URL(".", site),
      },
    );
  // The app's vendored simulator is generated from packages/drone.
  if (existsSync(new URL("../packages/drone", site)))
    execFileSync("python3", ["../scripts/sync_drone_vendor.py", "--check"], {
      cwd: new URL(".", site),
    });
});

test("the telemetry demo exercises Gin-compatible requests and keeps SQLite rows across runs", async () => {
  const { GoBrowser } = await import("../src/lib/go-browser.ts");
  const read = async (path) => JSON.parse(await readFile(new URL(path, site), "utf8"));
  const [manifest, source] = await Promise.all([read("src/lib/go-toolchain.json"), read("src/content/telemetry-demo.json")]);
  const gin = catalog.templates.find((t) => t.id === "gin-api");
  const vendor = Object.fromEntries(Object.entries(gin.files).filter(([path]) => path.startsWith("vendor/")));
  const files = {
    ...vendor,
    ...driver.files,
    "vendor/modules.txt": gin.files["vendor/modules.txt"] + driver.modulesStanza,
    "go.mod": `module telemetry-demo\n\ngo 1.27\n\nrequire (\n github.com/gin-gonic/gin v0.0.0-gopherforge-preview\n ${driver.module} ${driver.version}\n)\n`,
    "main.go": source.main,
  };
  const engine = new GoBrowser(manifest, (asset) => readFile(new URL("public" + asset.url, site)), () => {});
  const first = await engine.perform(files, "run", "", { sqlite: async () => new GoSQLiteBridge(sqlite3, {}) });
  assert.equal(first.exitCode, 0, first.stderr);
  assert.ok(first.databases?.["telemetry-demo.db"]);
  const body = [{ device: "board-a", id: "s-1", ms: 100, tempC: 20.5 }, { device: "board-a", id: "s-2", ms: 400, tempC: 21.1 }];
  assert.ok(first.stdout.includes(JSON.stringify(body)));
  assert.match(first.stdout, /device=missing → 200 \[\]/);
  const second = await engine.perform(files, "run", "", { sqlite: async () => new GoSQLiteBridge(sqlite3, first.databases) });
  assert.equal(second.exitCode, 0, second.stderr);
  assert.equal(second.stdout, first.stdout);
});
