import test from "node:test";
import assert from "node:assert/strict";
import { readFile, stat } from "node:fs/promises";
import { newsDetailSection } from "../src/lib/news-image-layout.ts";
const json = async (path) =>
  JSON.parse(await readFile(new URL(path, import.meta.url), "utf8"));
const news = await json("../src/content/news.json");
const images = await json("../src/content/news-images.json");
// Five guides written on 3 December 2026 for the empty days before the
// late-November editions.
const editions = {
  websafe: "2026-11-22",
  reconciler: "2026-11-23",
  gocontainer: "2026-11-24",
  sqliteschema: "2026-11-25",
  dronelink: "2026-11-26",
};
const added = news.filter((n) => n.imagePrefix in editions);

test("five December guides are long, sourced and dated by edition", () => {
  assert.equal(added.length, 5);
  for (const n of added) {
    assert.equal(n.kind, "guide");
    assert.equal(n.editionDate, editions[n.imagePrefix]);
    assert.equal(n.publishedAt, "2026-12-03");
    assert.ok(n.description.length <= 160, n.slug);
    const body = n.sections.map((s) => s.body).join("\n");
    const prose = body
      .replace(/```[\s\S]*?```/g, "")
      .replace(/\[([^\]]+)\]\([^)]+\)/g, "$1");
    const words = prose.split(/\s+/).filter(Boolean).length;
    assert.ok(words >= 2500, `${n.slug}: ${words} prose words`);
    assert.equal(n.proseWordCount, words, n.slug);
    assert.ok(n.sources.length >= 6, n.slug);
    assert.ok(n.sections.every((s) => s.body.length > 100), n.slug);
    assert.match(n.sections[0].body, /November 2026 edition/);
    assert.match(n.sections[0].body, /3 December 2026/);
    assert.ok(body.includes("/downloads/go-engineering-lab-20261203.zip"));
    assert.doesNotMatch(JSON.stringify(n), /[\u0400-\u04FF]|\/Users\//);
  }
  const drones = added.find((n) => n.imagePrefix === "dronelink");
  assert.match(drones.title, /drone/i);
});

test("their internal links resolve and related links are reciprocal", async () => {
  const courses = (await json("../src/content/specialized-courses.json"))
    .courses;
  const templates = (await json("../src/content/project-templates.json"))
    .templates;
  for (const n of added) {
    const body = n.sections.map((s) => s.body).join("\n");
    for (const m of body.matchAll(/\]\((\/[^)#\s]*)(?:#[^)]*)?\)/g)) {
      const [kind, id] = m[1].slice(1).split("/");
      const ok =
        kind === "news"
          ? news.some((x) => x.slug === id)
          : kind === "courses"
            ? !id || courses.some((c) => c.id === id)
            : kind === "templates"
              ? !id || templates.some((t) => t.id === id)
              : ["playground", "downloads", "terminal", "learn", "interview"].includes(kind);
      assert.ok(ok, `${n.slug} links ${m[1]}`);
    }
    for (const slug of n.related) {
      const other = news.find((x) => x.slug === slug);
      assert.ok(other, slug);
      assert.ok(other.related.includes(n.slug), `${slug} → ${n.slug}`);
    }
  }
});

test("each guide has three generated images and a placed detail figure", async () => {
  for (const n of added) {
    for (const suffix of ["hero", "detail", "infographic"]) {
      const im = images[`${n.imagePrefix}-${suffix}`];
      assert.ok(im, `${n.imagePrefix}-${suffix}`);
      assert.ok(im.alt.length > 20);
      const file = await stat(new URL(`../public${im.src}`, import.meta.url));
      assert.ok(file.size > 20000, im.src);
    }
    assert.ok(n.sections.some((s) => s.id === newsDetailSection[n.imagePrefix]));
  }
  await stat(
    new URL("../public/downloads/go-engineering-lab-20261203.zip", import.meta.url),
  );
});
