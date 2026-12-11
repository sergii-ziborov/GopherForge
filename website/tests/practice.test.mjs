import test from "node:test";
import assert from "node:assert/strict";
import { existsSync } from "node:fs";
import { readFile } from "node:fs/promises";
import {
  boardURL,
  cardAnchor,
  cardURL,
  deckSlug,
  deckURL,
  firstTryPairs,
  judgeChoice,
  judgeOrder,
  linkedLessons,
  permutations,
  practiceOrder,
  practicePaths,
  requeueAgain,
  reviewForLesson,
  rightColumnOrder,
  startingOrder,
  traceURL,
} from "../src/lib/knowledge-core.ts";
import { parsePracticeProgress } from "../src/lib/practice-progress.ts";

const url = (p) => new URL(p, import.meta.url);
const read = async (p) => JSON.parse(await readFile(url(p), "utf8"));
const bundle = await read("../src/content/knowledge-go.json");
const units = await read("../src/content/course.json");
const lessonIDs = new Set(units.flatMap((u) => u.lessons.map((l) => l.id)));

// A small seeded generator, so shuffle tests are reproducible.
const seeded = (seed) => () => {
  seed = (seed * 1103515245 + 12345) % 2147483648;
  return seed / 2147483648;
};

// MARK: - One reviewed source

test("the website reads the same knowledge bytes the app ships", async (t) => {
  const native = url("../../GopherForge/Resources/KnowledgeGo.json");
  if (!existsSync(native)) return t.skip("no app copy in this checkout");
  const [web, app] = await Promise.all([
    readFile(url("../src/content/knowledge-go.json")),
    readFile(native),
  ]);
  assert.ok(web.equals(app), "src/content/knowledge-go.json differs from KnowledgeGo.json");
});

test("only the shared document is imported for practice content", async () => {
  const lib = await readFile(url("../src/lib/knowledge.ts"), "utf8");
  assert.match(lib, /from "@\/content\/knowledge-go\.json"/);
  const imports = [...lib.matchAll(/from "(@\/content\/[^"]+)"/g)].map((m) => m[1]);
  assert.deepEqual(imports, ["@/content/knowledge-go.json"]);
});

test("decks, cards, boards and traces have stable unique identities", () => {
  assert.equal(bundle.schemaVersion, 1);
  assert.equal(bundle.courseId, "go");
  assert.ok(bundle.decks.length >= 10);
  const slugs = bundle.decks.map((d) => deckSlug(d.id));
  assert.equal(new Set(slugs).size, slugs.length);
  for (const slug of slugs) assert.match(slug, /^[a-z0-9-]+$/);
  const cardIDs = bundle.cards.map((c) => c.id);
  assert.equal(new Set(cardIDs).size, cardIDs.length);
  const deckIDs = new Set(bundle.decks.map((d) => d.id));
  for (const card of bundle.cards) {
    assert.match(card.id, /^go\.semantics\.\d{3}$/);
    assert.ok(deckIDs.has(card.deckId), `${card.id}: deck ${card.deckId}`);
    assert.match(cardAnchor(card.id), /^go-semantics-\d{3}$/);
    assert.ok(card.front.prompt && card.back.answer && card.back.why, card.id);
    for (const ref of card.references) assert.match(ref, /^https:\/\/(go\.dev|pkg\.go\.dev)\//, card.id);
  }
  // Every deck holds ten cards; a partial draft is only ever smaller.
  if (bundle.cards.length === bundle.decks.length * 10)
    for (const deck of bundle.decks)
      assert.equal(bundle.cards.filter((c) => c.deckId === deck.id).length, 10, deck.id);
  assert.ok(bundle.cards.length <= bundle.decks.length * 10);
  const traceIDs = bundle.traces.map((t) => t.id);
  assert.equal(new Set(traceIDs).size, traceIDs.length);
  for (const id of traceIDs) assert.match(traceURL(id), /^\/practice\/trace-the-code\/t\d{2}$/);
});

// MARK: - Lesson links

test("every lesson the practice content links to is a real lesson page", () => {
  const links = linkedLessons(bundle);
  for (const { from, lessonID } of links)
    assert.ok(lessonIDs.has(lessonID), `${from} links missing lesson ${lessonID}`);
  // Compare links and board/trace cards point at cards that exist.
  const cards = new Set(bundle.cards.map((c) => c.id));
  for (const card of bundle.cards)
    for (const id of card.compare) assert.ok(cards.has(id), `${card.id} compares ${id}`);
  for (const board of bundle.boards)
    for (const pair of board.pairs) assert.ok(cards.has(pair.cardId), `${pair.id}: ${pair.cardId}`);
  for (const trace of bundle.traces)
    for (const id of trace.cardIds) assert.ok(cards.has(id), `${trace.id}: ${id}`);
});

test("lessons link back to exactly the cards, boards and traces built on them", () => {
  for (const card of bundle.cards) {
    const review = reviewForLesson(bundle, card.primaryLessonId);
    assert.ok(review.cards.includes(card), card.id);
    assert.equal(cardURL(card), `${deckURL(card.deckId)}#${cardAnchor(card.id)}`);
  }
  for (const lessonID of lessonIDs) {
    const review = reviewForLesson(bundle, lessonID);
    for (const card of review.cards) assert.equal(card.primaryLessonId, lessonID);
    for (const board of review.boards)
      assert.ok(board.pairs.some((p) => review.cards.some((c) => c.id === p.cardId)));
    for (const board of review.boards) assert.match(boardURL(board.id), /#m\d{2}$/);
  }
});

test("the lesson page renders the review block", async () => {
  const page = await readFile(url("../src/app/learn/[id]/page.tsx"), "utf8");
  assert.match(page, /<LessonReview lessonID=\{l\.id\} \/>/);
  assert.match(page, /href="#review">Review this lesson/);
});

// MARK: - Pages and sitemap

test("every deck has a page, and every deck with cards a sitemap entry", async () => {
  const topic = await readFile(url("../src/app/practice/cards/go/[topic]/page.tsx"), "utf8");
  assert.match(topic, /export const dynamicParams = false/);
  assert.match(topic, /knowledge\.decks\.map\(\(deck\) => \(\{ topic: deckSlug\(deck\.id\) \}\)\)/);
  const paths = practicePaths(bundle);
  assert.equal(new Set(paths).size, paths.length);
  for (const deck of bundle.decks) {
    const has = bundle.cards.some((c) => c.deckId === deck.id);
    assert.equal(paths.includes(deckURL(deck.id)), has, deck.id);
  }
  for (const trace of bundle.traces) assert.ok(paths.includes(traceURL(trace.id)));
  assert.ok(paths.includes("/practice"));
  if (bundle.boards.length) assert.ok(paths.includes("/practice/connect-the-rules"));
  const sitemap = await readFile(url("../src/app/sitemap.ts"), "utf8");
  assert.match(sitemap, /practicePaths\(knowledge\)\.map/);
});

const built = url("../.next/server/app/");
const builtPage = (path) => url(`../.next/server/app${path}.html`);
const hasBuild = () => existsSync(builtPage("/practice"));
const escapeHTML = (s) =>
  s
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;")
    .replaceAll("'", "&#x27;");
// Knowledge text is plain (backticks only mark code), so each plain or code
// segment appears verbatim in the server HTML once escaped.
const rendered = (html, text) =>
  text
    .split("`")
    .filter((segment) => segment.trim())
    .every((segment) => html.includes(escapeHTML(segment)));

test("built sitemap lists every practice page", async (t) => {
  if (!hasBuild()) return t.skip("run pnpm build to check the built sitemap");
  const xml = await readFile(url("../.next/server/app/sitemap.xml.body"), "utf8");
  for (const path of practicePaths(bundle))
    assert.ok(xml.includes(`<loc>https://gopherforge.app${path}</loc>`), path);
});

test("topic pages render every question and answer on the server", async (t) => {
  if (!hasBuild()) return t.skip("run pnpm build to check prerendered HTML");
  for (const deck of bundle.decks) {
    const cards = bundle.cards.filter((c) => c.deckId === deck.id);
    const html = await readFile(builtPage(deckURL(deck.id)), "utf8");
    assert.match(html, new RegExp(`<link rel="canonical" href="https://gopherforge.app${deckURL(deck.id)}"`));
    if (!cards.length) {
      assert.match(html, /<meta name="robots" content="noindex/);
      continue;
    }
    assert.doesNotMatch(html, /<meta name="robots" content="noindex/);
    for (const card of cards) {
      assert.ok(html.includes(`id="${cardAnchor(card.id)}"`), card.id);
      for (const text of [card.front.prompt, card.back.answer, card.back.why, card.back.fix, card.back.diagram?.summary])
        if (text) assert.ok(rendered(html, text), `${card.id}: ${text.slice(0, 50)}`);
      assert.ok(html.includes(`href="/learn/${card.primaryLessonId}"`), `${card.id} lesson link`);
    }
  }
});

test("games and lesson review blocks are complete without JavaScript", async (t) => {
  if (!hasBuild()) return t.skip("run pnpm build to check prerendered HTML");
  if (bundle.boards.length) {
    const html = await readFile(builtPage("/practice/connect-the-rules"), "utf8");
    for (const board of bundle.boards)
      for (const pair of board.pairs)
        for (const text of [pair.left, pair.right, pair.why])
          assert.ok(rendered(html, text), `${pair.id}: ${text.slice(0, 40)}`);
  }
  for (const trace of bundle.traces) {
    const html = await readFile(builtPage(traceURL(trace.id)), "utf8");
    assert.match(html, /STEP-BY-STEP MODEL/);
    for (const input of trace.inputs) {
      for (const step of input.steps) assert.ok(rendered(html, step.note), `${trace.id}: ${step.note}`);
      for (const c of input.checkpoints) {
        assert.ok(rendered(html, c.prompt), `${trace.id}/${c.id}`);
        assert.ok(rendered(html, c.explanation), `${trace.id}/${c.id} explanation`);
      }
    }
  }
  const lesson = bundle.cards[0]?.primaryLessonId;
  if (lesson) {
    const html = await readFile(url(`../.next/server/app/learn/${lesson}.html`), "utf8");
    assert.match(html, /Review this lesson\./);
    for (const card of reviewForLesson(bundle, lesson).cards)
      assert.ok(html.includes(`href="${cardURL(card)}"`), card.id);
  }
  assert.ok(existsSync(built));
});

// MARK: - Trace the Code judging

/** Valid iff every constraint keeps its order; the first broken rule is the reason. */
const expected = (order, checkpoint) => {
  const at = new Map(order.map((id, i) => [id, i]));
  return checkpoint.constraints.find((r) => at.get(r.before) > at.get(r.after));
};

const sampleOrder = {
  id: "sample",
  afterStep: 0,
  prompt: "Arrange the events in an order that can happen",
  kind: "order",
  tokens: [
    { id: "w", text: "x = 42" },
    { id: "s", text: "ch <- true" },
    { id: "r", text: "<-ch" },
    { id: "o", text: "y = 1" },
    { id: "p", text: "print(x)" },
  ],
  constraints: [
    { before: "w", after: "s", reason: "The writer assigns x before it sends." },
    { before: "s", after: "r", reason: "The receive completes after the matching send." },
    { before: "r", after: "p", reason: "The reader prints x only after the receive." },
  ],
  explanation: "Only the happens-before edges matter.",
};

const orderCheckpoints = [
  sampleOrder,
  ...bundle.traces.flatMap((t) =>
    t.inputs.flatMap((i) => i.checkpoints.filter((c) => c.kind === "order")),
  ),
];

test("order checkpoints accept every valid linearization and reject violations with their reason", () => {
  for (const checkpoint of orderCheckpoints) {
    const ids = checkpoint.tokens.map((t) => t.id);
    let valid = 0;
    for (const order of permutations(ids)) {
      const broken = expected(order, checkpoint);
      const verdict = judgeOrder(order, checkpoint);
      if (broken) {
        assert.equal(verdict.correct, false, `${checkpoint.id}: ${order}`);
        assert.equal(verdict.reason, broken.reason, `${checkpoint.id}: ${order}`);
      } else {
        valid++;
        assert.deepEqual(verdict, { correct: true }, `${checkpoint.id}: ${order}`);
      }
    }
    assert.ok(valid > 0, `${checkpoint.id}: no valid order`);
    assert.equal(judgeOrder(ids.slice(1), checkpoint).correct, false);
    assert.equal(judgeOrder([ids[0], ...ids.slice(0, -1)], checkpoint).correct, false);
    const start = startingOrder(checkpoint, seeded(7));
    assert.deepEqual([...start].sort(), [...ids].sort());
  }
  // A free event can go anywhere: 5 positions for y = 1 around a fixed chain.
  const valid = permutations(sampleOrder.tokens.map((t) => t.id)).filter(
    (o) => judgeOrder(o, sampleOrder).correct,
  );
  assert.equal(valid.length, 5);
  assert.equal(
    judgeOrder(["r", "w", "s", "o", "p"], sampleOrder).reason,
    "The receive completes after the matching send.",
  );
  assert.equal(judgeOrder(["w", "s", "r", "p", "p"], sampleOrder).reason, "Place every event exactly once.");
  // The starting order is never already a solution when a wrong one exists.
  for (let seed = 1; seed < 40; seed++)
    assert.equal(judgeOrder(startingOrder(sampleOrder, seeded(seed)), sampleOrder).correct, false);
});

test("choice checkpoints accept every listed correct option", () => {
  const choices = [
    {
      id: "select",
      kind: "choice",
      options: [
        { id: "a", text: "case <-a" },
        { id: "b", text: "case <-b" },
        { id: "d", text: "default", whyNot: "Default runs only when no case is ready." },
      ],
      correct: ["a", "b"],
    },
    ...bundle.traces.flatMap((t) => t.inputs.flatMap((i) => i.checkpoints.filter((c) => c.kind === "choice"))),
  ];
  for (const c of choices)
    for (const option of c.options) {
      const verdict = judgeChoice(option.id, c);
      if (c.correct.includes(option.id)) assert.deepEqual(verdict, { correct: true });
      else {
        assert.equal(verdict.correct, false);
        assert.equal(verdict.reason, option.whyNot ?? "That is not what happens at this point.");
      }
    }
});

test("trace steps and checkpoints stay within their scenario", () => {
  for (const trace of bundle.traces) {
    assert.ok(trace.inputs.length >= 1, trace.id);
    for (const input of trace.inputs) {
      const code = input.code ?? trace.code;
      for (const step of input.steps) assert.ok(step.line >= 1 && step.line <= code.length, trace.id);
      for (const c of input.checkpoints) {
        assert.ok(c.afterStep >= 0 && c.afterStep < input.steps.length, `${trace.id}/${c.id}`);
        if (c.kind === "choice") assert.ok(c.correct.length >= 1, `${trace.id}/${c.id}`);
      }
    }
  }
});

// MARK: - Connect the Rules

test("board pairs are unique per board and every board has one solution by ID", () => {
  const allPairIDs = bundle.boards.flatMap((b) => b.pairs.map((p) => p.id));
  assert.equal(new Set(allPairIDs).size, allPairIDs.length);
  const norm = (s) => s.trim().toLowerCase().replace(/\s+/g, " ");
  for (const board of bundle.boards) {
    assert.ok(board.pairs.length >= 3 && board.pairs.length <= 5, board.id);
    const ids = board.pairs.map((p) => p.id);
    assert.equal(new Set(ids).size, ids.length, board.id);
    assert.equal(new Set(board.pairs.map((p) => norm(p.left))).size, ids.length, `${board.id} left`);
    assert.equal(new Set(board.pairs.map((p) => norm(p.right))).size, ids.length, `${board.id} right`);
    assert.equal(new Set(board.pairs.map((p) => p.cardId)).size, ids.length, `${board.id} cards`);
    for (const pair of board.pairs) assert.ok(pair.why.length > 0, pair.id);
  }
});

test("the right column is reshuffled and never left beside its prompts", () => {
  const ids = ["M.1", "M.2", "M.3", "M.4", "M.5"];
  const seen = new Set();
  for (let seed = 1; seed < 60; seed++) {
    const order = rightColumnOrder(ids, seeded(seed));
    assert.deepEqual([...order].sort(), ids);
    assert.ok(order.every((id, i) => id !== ids[i]), order.join());
    seen.add(order.join());
  }
  assert.ok(seen.size > 10);
  const board = { id: "M", title: "", summary: "", pairs: ids.map((id) => ({ id })) };
  assert.deepEqual(firstTryPairs(board, ["M.2", "M.4"]), ["M.1", "M.3", "M.5"]);
});

// MARK: - Cards practice in this browser

test("Again comes back after a few cards and leads the next session", () => {
  const q = ["a", "b", "c", "d", "e"];
  assert.deepEqual(requeueAgain(q, 0), ["a", "b", "c", "d", "a", "e"]);
  assert.deepEqual(requeueAgain(q, 3), ["a", "b", "c", "d", "e", "d"]);
  const marks = {
    b: { good: 1, again: 0, last: "good", at: "" },
    d: { good: 0, again: 1, last: "again", at: "" },
  };
  assert.deepEqual(practiceOrder(q, marks), ["d", "a", "c", "e", "b"]);
});

test("stored practice results are sanitized", () => {
  assert.deepEqual(parsePracticeProgress("not json"), { version: 1, cards: {}, boards: {}, traces: {} });
  const parsed = parsePracticeProgress(
    JSON.stringify({
      version: 1,
      cards: {
        "go.semantics.013": { good: 2, again: -1, last: "good", at: "2026-12-07T00:00:00Z" },
        "go.semantics.014": { last: "maybe" },
        "<script>": { good: 1, again: 0, last: "good" },
      },
      boards: { M01: { firstTry: 3.7, total: 5, missed: ["M01.2", 4] } },
      traces: "nope",
    }),
  );
  assert.deepEqual(Object.keys(parsed.cards), ["go.semantics.013"]);
  assert.equal(parsed.cards["go.semantics.013"].again, 0);
  assert.deepEqual(parsed.boards.M01, { at: "", firstTry: 3, total: 5, missed: ["M01.2"] });
  assert.deepEqual(parsed.traces, {});
});
