import test from "node:test";
import assert from "node:assert/strict";
import { readFile, stat } from "node:fs/promises";
import {
  newsDetailSection,
  newsExtraFigures,
} from "../src/lib/news-image-layout.ts";
const json = async (path) =>
  JSON.parse(await readFile(new URL(path, import.meta.url), "utf8"));
const news = await json("../src/content/news.json");
const images = await json("../src/content/news-images.json");
const editions = {
  iterflow: "2026-11-27",
  routerfit: "2026-11-28",
  sqliteflow: "2026-11-29",
  interviewroom: "2026-11-30",
};
const added = news.filter((n) => n.imagePrefix in editions);

test("four late-November guides are long, sourced and correctly dated", () => {
  assert.equal(added.length, 4);
  for (const n of added) {
    assert.equal(n.kind, "guide");
    assert.equal(n.editionDate, editions[n.imagePrefix]);
    assert.equal(n.publishedAt, "2026-11-30");
    assert.ok(n.description.length <= 160, n.slug);
    const body = n.sections.map((s) => s.body).join("\n");
    const prose = body
      .replace(/```[\s\S]*?```/g, "")
      .replace(/\[([^\]]+)\]\([^)]+\)/g, "$1");
    const words = prose.split(/\s+/).filter(Boolean).length;
    assert.ok(words >= 2500, `${n.slug}: ${words} prose words`);
    assert.equal(n.proseWordCount, words, n.slug);
    assert.ok(n.sources.length >= 4, n.slug);
    assert.ok(
      n.sections.every((s) => s.body.length > 100),
      n.slug,
    );
    assert.ok(body.includes("/downloads/go-engineering-lab-20261130.zip"));
    assert.doesNotMatch(body, /[\u0400-\u04FF]|\/Users\//);
  }
});

test("their internal links resolve and related links are reciprocal", async () => {
  const lessons = (await json("../src/content/course.json")).flatMap(
    (u) => u.lessons,
  );
  const questions = (await json("../src/content/interview.json")).questions;
  const courses = (await json("../src/content/specialized-courses.json"))
    .courses;
  const templates = (await json("../src/content/project-templates.json"))
    .templates;
  for (const n of added) {
    const body = n.sections.map((s) => s.body).join("\n");
    for (const m of body.matchAll(/\]\((\/[^)#\s]*)(?:#[^)]*)?\)/g)) {
      const [kind, id] = m[1].slice(1).split("/");
      const ok =
        kind === "learn"
          ? !id || lessons.some((l) => l.id === id)
          : kind === "interview"
            ? !id || questions.some((q) => q.id === id)
            : kind === "news"
              ? news.some((x) => x.slug === id)
              : kind === "courses"
                ? !id || courses.some((c) => c.id === id)
                : kind === "templates"
                  ? !id || templates.some((t) => t.id === id)
                  : ["playground", "downloads", "guide"].includes(kind);
      assert.ok(ok, `${n.slug} links ${m[1]}`);
    }
    for (const slug of n.related) {
      const other = news.find((x) => x.slug === slug);
      assert.ok(other, slug);
      assert.ok(other.related.includes(n.slug), `${slug} → ${n.slug}`);
    }
  }
});

test("each guide has three generated images, placed sections and the Playground screenshot", async () => {
  for (const n of added) {
    for (const suffix of ["hero", "detail", "infographic"]) {
      const im = images[`${n.imagePrefix}-${suffix}`];
      assert.ok(im, `${n.imagePrefix}-${suffix}`);
      assert.ok(im.alt.length > 20);
      const file = await stat(new URL(`../public${im.src}`, import.meta.url));
      assert.ok(file.size > 20000, im.src);
    }
    assert.ok(
      n.sections.some((s) => s.id === newsDetailSection[n.imagePrefix]),
    );
  }
  const [shot] = newsExtraFigures.interviewroom;
  assert.equal(shot.suffix, "screenshot");
  assert.equal(shot.screenshot, true);
  const interview = added.find((n) => n.imagePrefix === "interviewroom");
  assert.ok(interview.sections.some((s) => s.id === shot.afterSection));
  await stat(
    new URL(
      "../public/images/news/interviewroom-screenshot.webp",
      import.meta.url,
    ),
  );
  await stat(
    new URL(
      "../public/downloads/go-engineering-lab-20261130.zip",
      import.meta.url,
    ),
  );
});
