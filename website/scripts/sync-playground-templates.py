#!/usr/bin/env python3
"""Copies the app's project templates into the browser Playground.

The iOS app's templates (GopherForge/Projects/Templates) were each compiled
for wasip1, run, vetted and tested before they were added. The Playground
offers the same projects, so this reads the Swift catalog instead of keeping a
second copy by hand, and writes src/content/playground-templates.json.

Run from website/:  python3 scripts/sync-playground-templates.py
Add --check to fail when the JSON is out of date.
"""
import json
import re
import sys
from pathlib import Path

WEBSITE = Path(__file__).resolve().parent.parent
APP = WEBSITE.parent / "GopherForge"
OUT = WEBSITE / "src/content/playground-templates.json"

CATALOG = [
    APP / "Projects/Templates/ProjectTemplate.swift",
    APP / "Projects/Templates/ProjectTemplateCatalogAPIs.swift",
    APP / "Projects/Templates/ProjectTemplateCatalogWeb.swift",
    APP / "Projects/Templates/ProjectTemplateCatalogTools.swift",
    APP / "Projects/Templates/ProjectTemplateCatalogData.swift",
    APP / "Projects/Templates/ProjectTemplateCatalogRobotics.swift",
]
GIN_VENDOR = APP / "Examples/GoExampleGinVendor.swift"
GIN_REPLAY = APP / "Examples/GoExampleGinReplay.swift"
SQLITE_VENDOR = APP / "Examples/GoSQLiteVendor.swift"
DRONE_VENDOR = APP / "Examples/GoDroneVendor.swift"
GO_LANGUAGE = APP / "Compiler/Toolchain/GoLanguage.swift"

# The Playground shows databases in Files, not in the app's Project >
# Databases screen; only comments and sample text change.
WEB_WORDING = {
    "sqlite-app": [
        (
            "main.go",
            "// Files under /sandbox are kept with the project between runs. Open\n"
            "// Project > Databases to browse tasks.db, or to run your own SQL against it.",
            "// Files under /sandbox are kept with the project between runs. Open\n"
            "// tasks.db in Files to browse it, or to run your own SQL against it.",
        ),
        ("main.go", '"Open Project > Databases"', '"Open tasks.db in Files"'),
    ],
    "driver": [
        (
            "sqlite.go",
            "// Package sqlite is a database/sql driver for SQLite inside GopherForge on\n"
            "// iPhone and iPad.",
            "// Package sqlite is a database/sql driver for SQLite inside GopherForge:\n"
            "// the iPhone and iPad app and the browser Playground.",
        ),
        (
            "sqlite.go",
            "// server the import line is the only change. Statements run in the system\n"
            "// SQLite of the device through the app; files written under /sandbox are kept\n"
            "// with the project and can be browsed in Project > Databases.",
            "// server the import line is the only change. Statements run in the system\n"
            "// SQLite of the device in the app, or in SQLite compiled to WebAssembly in\n"
            "// the Playground; databases under /sandbox are kept with the project.",
        ),
    ],
}

ESCAPES = {"t": "\t", "n": "\n", "r": "\r", '"': '"', "'": "'", "\\": "\\", "0": "\0"}


def literal(text, at, values=None):
    """Reads the Swift string literal starting at text[at]; returns (value, end)."""
    values = values or {}
    if text.startswith('#"""', at):
        # A raw multi-line literal: no escapes, closed by """#.
        start = text.index("\n", at) + 1
        close = re.compile(r'\n([ \t]*)"""#').search(text, start - 1)
        indent = close.group(1)
        lines = []
        for line in text[start : close.start()].split("\n"):
            if line.strip() == "":
                lines.append("")
            elif line.startswith(indent):
                lines.append(line[len(indent) :])
            else:
                raise ValueError("Under-indented line in a raw literal: " + line)
        return "\n".join(lines), close.end()
    if text.startswith('"""', at):
        start = text.index("\n", at) + 1
        close = re.compile(r'\n([ \t]*)"""').search(text, start - 1)
        indent = close.group(1)
        body = text[start : close.start()]
        lines = []
        for line in body.split("\n"):
            if line.strip() == "":
                lines.append("")
            elif line.startswith(indent):
                lines.append(line[len(indent) :])
            else:
                raise ValueError("Under-indented line in a multi-line literal: " + line)
        raw, end = "\n".join(lines), close.end()
    elif text[at] == '"':
        i = at + 1
        while text[i] != '"':
            i += 2 if text[i] == "\\" else 1
        raw, end = text[at + 1 : i], i + 1
    else:
        raise ValueError("No string literal at " + text[at : at + 40])
    out, i = [], 0
    while i < len(raw):
        c = raw[i]
        if c != "\\":
            out.append(c)
            i += 1
            continue
        nxt = raw[i + 1]
        if nxt == "(":
            depth, j = 1, i + 2
            while depth:
                depth += {"(": 1, ")": -1}.get(raw[j], 0)
                j += 1
            expr = raw[i + 2 : j - 1]
            if expr not in values:
                raise ValueError("Unknown interpolation \\(" + expr + ")")
            out.append(values[expr])
            i = j
        elif nxt == "u":
            close_brace = raw.index("}", i)
            out.append(chr(int(raw[i + 3 : close_brace], 16)))
            i = close_brace + 1
        else:
            out.append(ESCAPES[nxt])
            i += 2
    return "".join(out), end


def static_string(path, name, values=None):
    text = path.read_text()
    match = re.search(r"static let " + re.escape(name) + r"(?:: String)? = ", text)
    return literal(text, match.end(), values)[0]


def dictionary(text, at, values=None):
    """Reads a Swift [String: String] literal whose "[" is at text[at]."""
    assert text[at] == "["
    i, out = at + 1, {}
    while True:
        while text[i] in " \t\n,":
            i += 1
        if text[i] == "]":
            return out, i + 1
        key, i = literal(text, i, values)
        i = text.index(":", i) + 1
        while text[i] in " \t\n":
            i += 1
        value, i = literal(text, i, values)
        out[key] = value


def module_path(title):
    lowered = "".join(c if c.isalnum() or c == "-" else "-" for c in title.lower())
    return "-".join(p for p in lowered.split("-") if p) or "gopherforge-project"


def go_mod(module, go, requirements=()):
    lines = ["module " + module, "", "go " + go]
    if requirements:
        lines += ["", "require ("]
        for path, version, indirect in sorted(requirements):
            lines.append("\t" + path + " " + version + (" // indirect" if indirect else ""))
        lines.append(")")
    return "\n".join(lines) + "\n"


def main():
    declared = re.search(r'declaredModuleVersion = "([^"]+)"', GO_LANGUAGE.read_text()).group(1)
    minimal_go = re.search(
        r'func minimal\(modulePath: String, goVersion: String = "([^"]+)"\)',
        (APP / "Projects/Module/GoModule.swift").read_text(),
    ).group(1)

    sqlite_text = SQLITE_VENDOR.read_text()
    sqlite_module = re.search(r'static let modulePath = "([^"]+)"', sqlite_text).group(1)
    sqlite_version = re.search(r'static let version = "([^"]+)"', sqlite_text).group(1)
    names = {"modulePath": sqlite_module, "version": sqlite_version}
    sources_at = re.search(r"static let sources: \[String: String\] = ", sqlite_text).end()
    sqlite_sources, _ = dictionary(sqlite_text, sources_at, names)
    sqlite_files = {
        "vendor/" + sqlite_module + "/" + name: source for name, source in sqlite_sources.items()
    }
    # The app's README says where its data lives on iPhone and iPad; the
    # Playground keeps it in the browser, so its copy says that instead.
    sqlite_files["vendor/" + sqlite_module + "/README.md"] = (
        "# " + sqlite_module + "\n\n"
        "SQLite for Go programs inside GopherForge. In the browser Playground,\n"
        "statements run in SQLite compiled to WebAssembly, and a database a\n"
        "program opens by name (app.db or /sandbox/app.db) is kept with the\n"
        "project in this browser. In the iPhone and iPad app they run in the\n"
        "system SQLite. On any other system, import _ \"modernc.org/sqlite\".\n"
    )
    stanza = static_string(SQLITE_VENDOR, "modulesStanza", names)
    # Words that name the app's screens; the code is unchanged.
    for path, before, after in WEB_WORDING.get("driver", []):
        key = "vendor/" + sqlite_module + "/" + path
        assert before in sqlite_files[key], (key, before)
        sqlite_files[key] = sqlite_files[key].replace(before, after)

    drone_text = DRONE_VENDOR.read_text()
    drone_module = re.search(r'static let modulePath = "([^"]+)"', drone_text).group(1)
    drone_version = re.search(r'static let version = "([^"]+)"', drone_text).group(1)
    drone_names = {"modulePath": drone_module, "version": drone_version}
    drone_sources, _ = dictionary(
        drone_text, re.search(r"static let sources: \[String: String\] = ", drone_text).end(), drone_names
    )
    drone_files = {"vendor/" + drone_module + "/" + n: src for n, src in drone_sources.items()}
    drone_files["vendor/" + drone_module + "/README.md"] = static_string(DRONE_VENDOR, "readme", drone_names)
    drone_stanza = static_string(DRONE_VENDOR, "modulesStanza", drone_names)

    gin_text = GIN_VENDOR.read_text()
    gin_module = re.search(r'static let modulePath = "([^"]+)"', gin_text).group(1)
    gin_version = re.search(r'static let version = "([^"]+)"', gin_text).group(1)
    gin_source = static_string(GIN_VENDOR, "source")
    gin_replay = static_string(GIN_REPLAY, "source")

    def gin_files(module):
        values = {
            "siteModule": module,
            "GoLanguage.declaredModuleVersion": declared,
            "modulePath": gin_module,
            "version": gin_version,
            "source": gin_source,
            "GoExampleGinReplay.source": gin_replay,
        }
        files_at = gin_text.index("[", gin_text.index("static func files(modulePath siteModule: String)"))
        files_at = gin_text.index("[", files_at + 1)
        # The function body's literal holds expressions like `source`, so
        # read it entry by entry.
        out, i = {}, files_at + 1
        while True:
            while gin_text[i] in " \t\n,":
                i += 1
            if gin_text[i] == "]":
                return out
            key, i = literal(gin_text, i, values)
            i = gin_text.index(":", i) + 1
            while gin_text[i] in " \t\n":
                i += 1
            if gin_text[i] == '"':
                value, i = literal(gin_text, i, values)
            else:
                end = min(gin_text.index(",", i), gin_text.index("\n", i))
                value, i = values[gin_text[i:end].strip()], end
            out[key] = value

    sections = {
        "basics": "Basics",
        "web": "Web and APIs",
        "commandLine": "Command line",
        "data": "Data",
        "robotics": "Robotics and simulation",
    }
    order = re.search(r"static let all: \[ProjectTemplate\] = \[(.*?)\]", CATALOG[0].read_text(), re.S).group(1)
    order = [n.strip() for n in order.replace("\n", " ").split(",") if n.strip()]

    templates = {}
    for path in CATALOG:
        text = path.read_text()
        starts = [m for m in re.finditer(r"static let (\w+) = ProjectTemplate\(", text)]
        for n, match in enumerate(starts):
            stop = starts[n + 1].start() if n + 1 < len(starts) else len(text)
            block = text[match.end() : stop]
            field = lambda name: re.search(name + r': "((?:[^"\\]|\\.)*)"', block).group(1)
            files_at = match.end() + block.index("files: [") + len("files: ")
            files, _ = dictionary(text, files_at)
            section = re.search(r"section: \.(\w+)", block)
            section = section.group(1) if section else "basics"
            deps = re.search(r"dependencies: \.(\w+)", block)
            deps = deps.group(1) if deps else "none"
            title = field("title")
            module = module_path(title)
            entry = {
                "id": field("id"),
                "title": title,
                "summary": field("summary"),
                "section": section,
                "entry": field("entryFile"),
                "dependency": {"bundledGin": "gin", "bundledSQLite": "sqlite", "bundledDrone": "drone"}.get(deps, deps),
            }
            if deps == "none":
                files["go.mod"] = go_mod(module, minimal_go)
            elif deps == "bundledGin":
                files.update(gin_files(module))
            elif deps == "bundledSQLite":
                files["go.mod"] = go_mod(module, minimal_go, [(sqlite_module, sqlite_version, False)])
                files["vendor/modules.txt"] = stanza
                files.update(sqlite_files)
            elif deps == "bundledDrone":
                files["go.mod"] = go_mod(module, minimal_go, [(drone_module, drone_version, False)])
                files["vendor/modules.txt"] = drone_stanza
                files.update(drone_files)
            elif deps == "modules":
                reqs = [
                    (p, v, i == "true")
                    for p, v, i in re.findall(
                        r'GoModule\.Requirement\(path: "([^"]+)", version: "([^"]+)", isIndirect: (true|false)\)',
                        block,
                    )
                ]
                sum_at = match.end() + block.index("sum: ") + len("sum: ")
                files["go.mod"] = go_mod(module, minimal_go, reqs)
                files["go.sum"] = literal(text, sum_at)[0]
                entry["downloads"] = [p for p, _, indirect in reqs if not indirect]
            else:
                raise ValueError("Unknown dependencies ." + deps)
            # Swift's multi-line literals drop the final newline that gofmt
            # and editors keep; restore it so Format changes nothing.
            for path, before, after in WEB_WORDING.get(entry["id"], []):
                assert before in files[path], (entry["id"], path, before)
                files[path] = files[path].replace(before, after)
            entry["files"] = {k: v if v.endswith("\n") else v + "\n" for k, v in sorted(files.items())}
            templates[match.group(1)] = entry

    missing = [n for n in order if n not in templates]
    if missing:
        raise SystemExit("Templates listed in ProjectTemplate.all were not found: " + ", ".join(missing))
    data = {
        "generatedFrom": "GopherForge/Projects/Templates (scripts/sync-playground-templates.py)",
        "sections": [{"id": k, "title": v} for k, v in sections.items()],
        "templates": [templates[n] for n in order],
        "sqlite": {
            "module": sqlite_module,
            "version": sqlite_version,
            "modulesStanza": stanza,
            "files": {k: v if v.endswith("\n") else v + "\n" for k, v in sorted(sqlite_files.items())},
        },
    }
    rendered = json.dumps(data, indent=2, ensure_ascii=False) + "\n"
    if "--check" in sys.argv:
        if not OUT.exists() or OUT.read_text() != rendered:
            raise SystemExit(str(OUT.relative_to(WEBSITE)) + " is out of date; run scripts/sync-playground-templates.py")
        print("playground-templates.json matches the app's catalog")
        return
    OUT.write_text(rendered)
    print("Wrote", OUT.relative_to(WEBSITE), "with", len(order), "templates")


if __name__ == "__main__":
    main()
