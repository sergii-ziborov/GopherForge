import {
  baseName,
  joinPath,
  parentOf,
  safeSourcePath,
} from "./playground-files.ts";

/**
 * The vendored gopherforge.app/sqlite driver, the same source as the app's
 * (playground-templates.ts reads it from the generated catalog).
 */
export type SQLiteDriver = {
  module: string;
  version: string;
  modulesStanza: string;
  files: Record<string, string>;
};

/** At most this many databases per project, as in the bridge. */
export const maximumDatabases = 16;

/** The header every SQLite database file starts with. */
const magic = "SQLite format 3\0";
export const isSQLiteFile = (bytes: Uint8Array) =>
  bytes.length === 0 ||
  (bytes.length >= 100 &&
    [...magic].every((c, i) => bytes[i] === c.charCodeAt(0)));

export const databaseExtension = /\.(db|sqlite|sqlite3|db3)$/;

/** "app" becomes app.db; other extensions are refused so files stay text. */
export function newDatabaseName(input: string) {
  const name = input
    .trim()
    .replace(/^\.?\/+/, "")
    .replace(/\/+$/, "");
  if (!name) throw new Error("Type a database name");
  const named = baseName(name).includes(".") ? name : name + ".db";
  if (!databaseExtension.test(named))
    throw new Error("End a database name with .db, .sqlite or .sqlite3");
  return named;
}

/** Why `path` cannot hold a new database in this project, or null. */
export function databaseConflict(
  files: Record<string, string>,
  databases: Record<string, unknown>,
  folders: string[],
  path: string,
) {
  if (!safeSourcePath(path))
    return "Use letters, digits, '.', '-', '_' and '/' in database names";
  if (Object.hasOwn(files, path) || Object.hasOwn(databases, path))
    return path + " already exists";
  const taken = [...Object.keys(files), ...Object.keys(databases), ...folders];
  if (taken.some((p) => p.startsWith(path + "/"))) return path + " is a folder";
  if (
    [...Object.keys(files), ...Object.keys(databases)].some((p) =>
      path.startsWith(p + "/"),
    )
  )
    return "A file and a folder cannot share a name";
  if (Object.keys(databases).length >= maximumDatabases)
    return `A project can keep at most ${maximumDatabases} databases`;
  return null;
}

export const hasSQLiteDriver = (
  files: Record<string, string>,
  driver: SQLiteDriver,
) => Object.keys(driver.files).every((p) => Object.hasOwn(files, p));

/**
 * Vendors gopherforge.app/sqlite into the project: its source under vendor/,
 * a modules.txt entry and a go.mod requirement, as the app's SQLite template
 * has them, so the project also builds with `go build` after an export.
 */
export function addSQLiteDriver(
  files: Record<string, string>,
  driver: SQLiteDriver,
) {
  const requireLine = driver.module + " " + driver.version;
  const next = { ...files, ...driver.files };
  const mod = files["go.mod"];
  if (mod === undefined)
    next["go.mod"] = `module playground\n\ngo 1.27\n\nrequire ${requireLine}\n`;
  else if (
    !new RegExp(
      "^\\s*(require\\s+)?" + driver.module.replaceAll(".", "\\.") + "\\s",
      "m",
    ).test(mod)
  ) {
    const block = /^require \($/m.exec(mod);
    next["go.mod"] = block
      ? mod.slice(0, block.index + block[0].length) +
        "\n\t" +
        requireLine +
        mod.slice(block.index + block[0].length)
      : mod.replace(/\n*$/, "\n") + "\nrequire " + requireLine + "\n";
  }
  const modules = files["vendor/modules.txt"] ?? "";
  if (!modules.includes("# " + driver.module + " "))
    next["vendor/modules.txt"] =
      (modules ? modules.replace(/\n*$/, "\n") : "") + driver.modulesStanza;
  return next;
}

/** How a Go program in this project opens `path`. */
export function goSnippet(path: string) {
  return `import (
\t"database/sql"

\t_ "gopherforge.app/sqlite"
)

db, err := sql.Open("sqlite", "${path}?_pragma=foreign_keys(1)&_pragma=busy_timeout(3000)")
if err != nil {
\tlog.Fatal(err)
}
defer db.Close()`;
}

/** The databases left under `folder` after it moves to `target`. */
export function moveDatabases<T>(
  databases: Record<string, T>,
  from: string,
  to: string,
) {
  return Object.fromEntries(
    Object.entries(databases).map(([p, v]) => [
      p === from || p.startsWith(from + "/") ? to + p.slice(from.length) : p,
      v,
    ]),
  );
}

/** A free name for a copy of `path`: app_copy.db, app_copy2.db… */
export function databaseCopyName(
  taken: (path: string) => boolean,
  path: string,
) {
  const dir = parentOf(path),
    name = baseName(path),
    dot = name.lastIndexOf("."),
    stem = dot > 0 ? name.slice(0, dot) : name,
    extension = dot > 0 ? name.slice(dot) : "";
  for (let n = 1; ; n++) {
    const candidate = joinPath(
      dir,
      `${stem}_copy${n === 1 ? "" : n}${extension}`,
    );
    if (!taken(candidate)) return candidate;
  }
}
