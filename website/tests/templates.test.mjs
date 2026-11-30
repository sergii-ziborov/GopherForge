import test from "node:test";
import assert from "node:assert/strict";
import { readFile, readdir } from "node:fs/promises";
const read = (p) => readFile(new URL(p, import.meta.url), "utf8");
const data = JSON.parse(await read("../src/content/project-templates.json"));

// The app's template catalog: Swift multiline strings, one per file, with the
// section and dependency kind of each template.
async function appCatalog() {
  const dir = new URL("../../GopherForge/Projects/Templates/", import.meta.url);
  const catalog = {};
  for (const name of await readdir(dir)) {
    const swift = await readFile(new URL(name, dir), "utf8");
    let current;
    for (const m of swift.matchAll(
      /id: "([^"]+)"|section: \.(\w+)|dependencies: \.(\w+)|"([^"\n]+)": """\n([\s\S]*?)\n( *)"""/g,
    )) {
      if (m[1]) {
        current = catalog[m[1]] = {
          section: "basics",
          dependency: "none",
          files: {},
        };
      } else if (m[2]) current.section = m[2];
      else if (m[3]) current.dependency = m[3];
      else
        current.files[m[4]] = m[5]
          .split("\n")
          .map((l) =>
            l.startsWith(m[6]) ? l.slice(m[6].length) : l.trimStart(),
          )
          .join("\n")
          .replace(
            /\\(t|n|\\|")/g,
            (_, c) => ({ t: "\t", n: "\n", "\\": "\\", '"': '"' })[c],
          );
    }
  }
  return catalog;
}

test("template pages match the app catalog and quote its code verbatim", async () => {
  const catalog = await appCatalog();
  assert.deepEqual(
    data.templates.map((t) => t.id).sort(),
    Object.keys(catalog).sort(),
  );
  const sections = {
    basics: "basics",
    web: "web",
    commandLine: "command-line",
    data: "data",
    robotics: "robotics",
  };
  const dependencies = {
    none: "none",
    bundledGin: "bundled-gin",
    bundledSQLite: "bundled-sqlite",
    bundledDrone: "bundled-drone",
    modules: "modules",
  };
  for (const t of data.templates) {
    const app = catalog[t.id];
    assert.equal(t.section, sections[app.section], t.id);
    assert.equal(t.dependency, dependencies[app.dependency], t.id);
    // Every source file in the app template appears in the page's file tree.
    for (const file of Object.keys(app.files))
      assert.ok(t.files.includes(file), `${t.id}: ${file}`);
    assert.ok(t.files.includes("go.mod"), t.id);
    assert.equal(t.files.includes("go.sum"), t.dependency === "modules", t.id);
    assert.ok(t.code.length > 0, t.id);
    for (const c of t.code)
      assert.ok(app.files[c.file]?.includes(c.code), `${t.id}: ${c.file}`);
  }
});

test("template metadata is unique, sized for search and links to real pages", async () => {
  const units = JSON.parse(await read("../src/content/course.json"));
  const lessons = new Set(units.flatMap((u) => u.lessons.map((l) => l.id)));
  const courses = new Set(
    JSON.parse(
      await read("../src/content/specialized-courses.json"),
    ).courses.map((c) => c.id),
  );
  // The SQLite course is published in the same update as the SQLite template.
  courses.add("sqlite");
  const all = data.templates;
  assert.equal(new Set(all.map((t) => t.id)).size, all.length);
  for (const key of ["seoTitle", "description"])
    assert.equal(
      new Set(data.templates.map((t) => t[key])).size,
      data.templates.length,
      key,
    );
  for (const t of data.templates) {
    assert.ok(t.seoTitle.length <= 70, t.seoTitle);
    assert.ok(t.description.length >= 100 && t.description.length <= 170, t.id);
    assert.ok(t.learn.length >= 3 && t.keywords.length >= 2, t.id);
    assert.ok(t.server.intro && t.server.commands, t.id);
    assert.ok(["now", "next"].includes(t.available), t.id);
  }
  for (const t of all) {
    assert.ok(
      data.sections.some((s) => s.id === t.section),
      t.id,
    );
    assert.ok(t.related.length > 0, t.id);
    for (const { href } of t.related) {
      const [, kind, rest] = href.match(/^\/(courses|learn)\/(.+)$/) ?? [];
      if (kind === "courses") assert.ok(courses.has(rest), href);
      else if (rest?.startsWith("units/"))
        assert.ok(
          units.some((u) => u.id === rest.slice(6)),
          href,
        );
      else assert.ok(lessons.has(rest), href);
    }
  }
  assert.ok(data.sections.every((s) => all.some((t) => t.section === s.id)));
  // Public tree: English only, no local paths or addresses.
  const text = JSON.stringify(data);
  assert.doesNotMatch(text, /[\u0400-\u04FF]|\/Users\/|\b\d{1,3}(\.\d{1,3}){3}\b/);
});

test("templates are in the sitemap, footer and homepage", async () => {
  const sitemap = await read("../src/app/sitemap.ts");
  assert.ok(sitemap.includes('"/templates"'));
  assert.ok(sitemap.includes("projectTemplates.map((t) => templateURL(t.id))"));
  assert.ok(sitemap.includes("templatesReviewedOn"));
  assert.equal(data.reviewedOn, "2026-12-01");
  assert.ok(
    (await read("../src/app/layout.tsx")).includes('href="/templates"'),
  );
  assert.ok((await read("../src/app/page.tsx")).includes('href="/templates"'));
});

test("the file tree shows folders first and collapses single-folder chains", async () => {
  const { fileTree } = await import("../src/lib/file-tree.ts");
  const gin = data.templates.find((t) => t.id === "gin-api");
  assert.equal(
    fileTree("gin-api", gin.files),
    [
      "gin-api/",
      "├── vendor/",
      "│   ├── github.com/gin-gonic/gin/",
      "│   │   ├── README.md",
      "│   │   ├── gin.go",
      "│   │   └── offline.go",
      "│   └── modules.txt",
      "├── books.go",
      "├── books_test.go",
      "├── go.mod",
      "└── main.go",
    ].join("\n"),
  );
});
