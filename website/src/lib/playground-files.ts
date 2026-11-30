import { strFromU8, strToU8, unzipSync, zipSync } from "fflate";
export const safeSourcePath = (path: string) =>
  /^[a-zA-Z0-9_./-]{1,180}$/.test(path) &&
  !path.startsWith("/") &&
  path
    .split("/")
    .every(
      (p) =>
        p && ![".", "..", "__proto__", "constructor", "prototype"].includes(p),
    );
export function validateSource(value: unknown): Record<string, string> {
  if (!value || typeof value !== "object" || Array.isArray(value))
    throw new Error("Choose a source project");
  const entries = Object.entries(value);
  if (entries.length < 1 || entries.length > 32)
    throw new Error("Use 1–32 text files");
  let total = 0;
  for (const [path, text] of entries) {
    if (!safeSourcePath(path)) throw new Error("Use safe relative file paths");
    if (typeof text !== "string" || text.includes("\0"))
      throw new Error("Only UTF-8 text files are supported");
    const size = new TextEncoder().encode(text).length;
    if (size > 65536) throw new Error("Each file must be at most 64 KiB");
    total += size;
    for (const [other] of entries)
      if (other !== path && other.startsWith(path + "/"))
        throw new Error("A file and a folder cannot use the same path");
  }
  if (total > 262144) throw new Error("The source limit is 256 KiB");
  if (typeof (value as Record<string, string>)["main.go"] !== "string")
    throw new Error("Keep main.go as the entry point");
  return Object.fromEntries(entries);
}
export function renameSource(
  files: Record<string, string>,
  from: string,
  to: string,
) {
  if (from === "main.go") throw new Error("Keep main.go as the entry point");
  const next: Record<string, string> = {};
  let found = false;
  for (const [path, text] of Object.entries(files)) {
    const renamed = path === from || path.startsWith(from + "/");
    found ||= renamed;
    const name = renamed ? to + path.slice(from.length) : path;
    if (Object.hasOwn(next, name) || (renamed && Object.hasOwn(files, name)))
      throw new Error("The destination already exists");
    next[name] = text;
  }
  if (!found) throw new Error("Choose an existing file or folder");
  return validateSource(next);
}
export const parentOf = (path: string) => {
  const slash = path.lastIndexOf("/");
  return slash < 0 ? "" : path.slice(0, slash);
};
export const joinPath = (dir: string, name: string) =>
  dir ? dir + "/" + name : name;
export const baseName = (path: string) => path.slice(path.lastIndexOf("/") + 1);

// Names people type without an extension that are not Go files.
const plainNames = new Set([
  "go.mod",
  "go.sum",
  "go.work",
  "Makefile",
  "Dockerfile",
  "LICENSE",
  "README",
]);
/** "util" becomes "util.go": a Go playground's new files are Go unless named otherwise. */
export function newFileName(input: string): string {
  const name = input
    .trim()
    .replace(/^(\.\/)+/, "")
    .replace(/^\/+|\/+$/g, "");
  if (!name) throw new Error("Type a file name");
  const base = baseName(name);
  return base.includes(".") || plainNames.has(base) ? name : name + ".go";
}

const goKeywords = new Set(
  "break case chan const continue default defer else fallthrough for func go goto if import interface map package range return select struct switch type var".split(
    " ",
  ),
);
const packageClause = /^[ \t]*package[ \t]+([A-Za-z_][A-Za-z0-9_]*)/m;
/** The package name a folder's Go files conventionally use. */
export function goPackageName(dir: string): string {
  if (!dir) return "main";
  const base = baseName(dir)
    .toLowerCase()
    .replace(/[^a-z0-9_]/g, "");
  const name = !base ? "pkg" : /^[a-z_]/.test(base) ? base : "pkg" + base;
  return goKeywords.has(name) ? name + "pkg" : name;
}
/** The package a new file must declare: whatever its folder's other Go files already use. */
export function packageFor(files: Record<string, string>, path: string) {
  const dir = parentOf(path);
  const siblings = Object.entries(files)
    .filter(([p]) => p !== path && p.endsWith(".go") && parentOf(p) === dir)
    .sort(
      ([a], [b]) =>
        Number(a.endsWith("_test.go")) - Number(b.endsWith("_test.go")),
    );
  for (const [, text] of siblings) {
    const name = text.match(packageClause)?.[1];
    if (name) return name.replace(/_test$/, "");
  }
  return goPackageName(dir);
}
const exported = (value: string) =>
  value
    .split(/[^A-Za-z0-9]+/)
    .filter(Boolean)
    .map((part) => part[0].toUpperCase() + part.slice(1))
    .join("")
    .replace(/^[0-9]+/, "");
/** What a new file starts with, so it compiles as soon as it exists. */
export function starterSource(files: Record<string, string>, path: string) {
  if (!path.endsWith(".go")) return "";
  const pkg = packageFor(files, path),
    stem = baseName(path).slice(0, -3);
  if (!stem.endsWith("_test")) return `package ${pkg}\n`;
  // TestMain(*testing.T) is rejected by go test: TestMain takes *testing.M.
  let test =
    "Test" + (exported(stem.slice(0, -5)) || exported(pkg) || "Example");
  if (test === "TestMain") test = "TestProgram";
  return `package ${pkg}\n\nimport "testing"\n\nfunc ${test}(t *testing.T) {\n\t// Call the code under test, then compare got with want.\n}\n`;
}
export function modulePath(files: Record<string, string>) {
  return (
    files["go.mod"]?.match(/^[ \t]*module[ \t]+(\S+)/m)?.[1] ?? "playground"
  );
}
/** A new package is a folder with one Go file whose package clause matches the folder. */
export function newPackage(
  files: Record<string, string>,
  parent: string,
  input: string,
) {
  const name = input.trim().replace(/^\/+|\/+$/g, "");
  if (!/^[a-z][a-z0-9_]{0,39}$/.test(name) || goKeywords.has(name))
    throw new Error(
      "Use a short lowercase Go name such as mathx: letters, digits and _",
    );
  const dir = joinPath(parent, name);
  if (Object.keys(files).some((p) => p === dir || p.startsWith(dir + "/")))
    throw new Error(dir + " already exists");
  const importPath = modulePath(files) + "/" + dir;
  return {
    name,
    dir,
    importPath,
    path: `${dir}/${name}.go`,
    text: `// Package ${name} is part of this project. Import it as "${importPath}".\npackage ${name}\n`,
  };
}
/** A free name for a copy that keeps _test.go files tests. */
export function duplicateName(files: Record<string, string>, path: string) {
  const dot =
    path.lastIndexOf(".") > path.lastIndexOf("/")
      ? path.lastIndexOf(".")
      : path.length;
  let stem = path.slice(0, dot),
    ext = path.slice(dot);
  if (stem.endsWith("_test") && ext === ".go") {
    stem = stem.slice(0, -5);
    ext = "_test.go";
  }
  for (let n = 1; ; n++) {
    const candidate = `${stem}_copy${n > 1 ? n : ""}${ext}`;
    if (!Object.hasOwn(files, candidate)) return candidate;
  }
}
/** Folders a person created that hold no file yet; they stay in this browser only. */
export function validFolders(value: unknown, files: Record<string, string>) {
  if (!Array.isArray(value)) return [];
  const seen = new Set<string>();
  for (const folder of value)
    if (
      typeof folder === "string" &&
      safeSourcePath(folder) &&
      !Object.hasOwn(files, folder) &&
      !Object.keys(files).some((p) => folder.startsWith(p + "/"))
    )
      seen.add(folder);
  return [...seen].slice(0, 64);
}
export const starters = {
  blank: {
    label: "Empty program",
    detail: "go.mod and a main.go that prints a line.",
    files: {
      "go.mod": "module playground\n\ngo 1.27.1\n",
      "main.go":
        'package main\n\nimport "fmt"\n\nfunc main() {\n\tfmt.Println("Hello, Go")\n}\n',
    },
  },
  package: {
    label: "Program with a package and tests",
    detail: "main.go imports playground/greet, which has its own test.",
    files: {
      "go.mod": "module playground\n\ngo 1.27.1\n",
      "main.go":
        'package main\n\nimport (\n\t"fmt"\n\n\t"playground/greet"\n)\n\nfunc main() {\n\tfmt.Println(greet.Hello("Go"))\n}\n',
      "greet/greet.go":
        '// Package greet builds greetings.\npackage greet\n\n// Hello returns a greeting for name.\nfunc Hello(name string) string {\n\treturn "Hello, " + name\n}\n',
      "greet/greet_test.go":
        'package greet\n\nimport "testing"\n\nfunc TestHello(t *testing.T) {\n\tif got, want := Hello("Go"), "Hello, Go"; got != want {\n\t\tt.Errorf("Hello(%q) = %q, want %q", "Go", got, want)\n\t}\n}\n',
    },
  },
} as const;
export type StarterKind = keyof typeof starters;
/** A ZIP of the project; databases go in as the .db files they are. */
export function exportSource(
  files: Record<string, string>,
  databases: Record<string, Uint8Array> = {},
) {
  return zipSync(
    {
      ...Object.fromEntries(
        Object.entries(validateSource(files)).map(([p, s]) => [p, strToU8(s)]),
      ),
      ...databases,
    },
    { level: 6 },
  );
}
const sqliteMagic = "SQLite format 3\0";
const isDatabaseEntry = (name: string, bytes: Uint8Array) =>
  /\.(db|sqlite|sqlite3|db3)$/.test(name) ||
  (bytes.length >= 100 &&
    [...sqliteMagic].every((c, i) => bytes[i] === c.charCodeAt(0)));
/**
 * Reads a ZIP or JSON copy of a project. SQLite databases in a ZIP (up to 16,
 * 32 MiB each) come back separately from the text source.
 */
export function importArchive(bytes: Uint8Array, name: string) {
  if (name.endsWith(".json")) {
    if (bytes.length > 2 * 1024 * 1024)
      throw new Error("Choose a source copy under 2 MiB");
    return {
      files: validateSource(JSON.parse(strFromU8(bytes))),
      databases: {} as Record<string, Uint8Array>,
    };
  }
  if (!name.endsWith(".zip"))
    throw new Error("Choose a ZIP or a GopherForge JSON source copy");
  let count = 0,
    total = 0,
    stored = 0;
  const archive = unzipSync(bytes, {
    filter: (file) => {
      if (file.name.endsWith("/")) return false;
      if (/\.(db|sqlite|sqlite3|db3)$/.test(file.name)) {
        if (
          file.originalSize > 32 * 1024 * 1024 ||
          (stored += file.originalSize) > 64 * 1024 * 1024
        )
          throw new Error("Databases in an import are limited to 32 MiB each");
        return true;
      }
      if (
        ++count > 32 ||
        file.originalSize > 65536 ||
        (total += file.originalSize) > 262144
      )
        throw new Error("Archive exceeds the 32-file / 256 KiB source limit");
      return true;
    },
  });
  const names = Object.keys(archive);
  let prefix = "";
  if (!names.includes("main.go")) {
    const roots = new Set(names.map((p) => p.split("/")[0]));
    if (roots.size === 1) prefix = [...roots][0] + "/";
  }
  const decoder = new TextDecoder("utf-8", { fatal: true });
  const files: Record<string, string> = {},
    databases: Record<string, Uint8Array> = {};
  for (const [path, data] of Object.entries(archive)) {
    const relative = path.slice(prefix.length);
    if (isDatabaseEntry(relative, data)) {
      if (!safeSourcePath(relative))
        throw new Error("Use safe relative file paths");
      if (Object.keys(databases).length >= 16)
        throw new Error("A project can keep at most 16 databases");
      databases[relative] = data;
    } else files[relative] = decoder.decode(data);
  }
  return { files: validateSource(files), databases };
}
export function importSource(bytes: Uint8Array, name: string) {
  return importArchive(bytes, name).files;
}
export const examples: Record<
  string,
  { label: string; files: Record<string, string>; stdin?: string }
> = {
  hello: {
    label: "Hello, Go",
    files: {
      "go.mod": "module playground\n\ngo 1.27.1\n",
      "main.go":
        'package main\n\nimport "fmt"\n\nfunc main() {\n\tfmt.Println("Hello from my browser")\n}\n',
    },
  },
  tests: {
    label: "Functions & tests",
    files: {
      "go.mod": "module playground\n\ngo 1.27.1\n",
      "main.go":
        'package main\n\nimport "fmt"\n\nfunc double(n int) int { return n * 2 }\n\nfunc main() { fmt.Println(double(21)) }\n',
      "main_test.go":
        'package main\n\nimport "testing"\n\nfunc TestDouble(t *testing.T) {\n\tfor _, n := range []int{0, 1, -3, 21} {\n\t\tif got := double(n); got != n*2 {\n\t\t\tt.Errorf("double(%d) = %d", n, got)\n\t\t}\n\t}\n}\n',
    },
  },
  input: {
    label: "Read standard input",
    stdin: "Gopher\n",
    files: {
      "go.mod": "module playground\n\ngo 1.27.1\n",
      "main.go":
        'package main\n\nimport (\n\t"bufio"\n\t"fmt"\n\t"os"\n)\n\nfunc main() {\n\tscanner := bufio.NewScanner(os.Stdin)\n\tif scanner.Scan() {\n\t\tfmt.Printf("Hello, %s!\\n", scanner.Text())\n\t}\n}\n',
    },
  },
  multi: {
    label: "Multiple packages",
    files: {
      "go.mod": "module playground\n\ngo 1.27.1\n",
      "main.go":
        'package main\n\nimport (\n\t"fmt"\n\t"playground/greet"\n)\n\nfunc main() { fmt.Println(greet.Hello("Go")) }\n',
      "greet/greet.go":
        'package greet\n\nfunc Hello(name string) string { return "Hello, " + name }\n',
      "greet/greet_test.go":
        'package greet_test\n\nimport (\n\t"testing"\n\t"playground/greet"\n)\n\nfunc TestHello(t *testing.T) {\n\tif greet.Hello("Go") != "Hello, Go" { t.Fatal("unexpected greeting") }\n}\n',
    },
  },
};
