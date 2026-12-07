// Practice & Review on the web: types, routes and judging for the shared
// knowledge document (src/content/knowledge-go.json, written by
// scripts/knowledge.py assemble and byte-identical to the app's copy).
//
// No imports and no JSON here, so node tests load this file directly and the
// pages, the sitemap and the browser games all use one implementation.

export type DiagramCell = {
  value: string;
  was?: string;
  highlight?: boolean;
  label?: string;
};
export type DiagramSpan = { label: string; from: number; to: number; cap?: number };
export type DiagramRow = { label: string; values: string[]; highlight?: boolean };
export type DiagramItem = {
  text: string;
  note?: string;
  level?: number;
  highlight?: boolean;
};
/** cells, table, stack, sequence or queue; any other kind shows its summary. */
export type KnowledgeDiagram = {
  kind: string;
  caption?: string;
  summary: string;
  cells?: DiagramCell[];
  spans?: DiagramSpan[];
  columns?: string[];
  rows?: DiagramRow[];
  items?: DiagramItem[];
  capacity?: number;
  closed?: boolean;
};

export type KnowledgeDeck = {
  id: string;
  number: number;
  title: string;
  summary: string;
  references: string[];
};

export type KnowledgeCard = {
  id: string;
  revision: number;
  deckId: string;
  title: string;
  conceptId: string;
  courseId: string;
  unitId: string;
  primaryLessonId: string;
  relatedLessonIds: string[];
  kind: string;
  difficulty: string;
  front: { prompt: string; code?: string };
  back: { answer: string; why: string; fix?: string; diagram?: KnowledgeDiagram };
  compare: string[];
  references: string[];
  executionMode: string;
  verification: string;
  moduleGo: string;
  app: string;
  nativeOnlyReason?: string;
  explainReason?: string;
  versionNote?: string;
  program?: string;
  expectedOutput?: string;
  acceptedOutputs?: string[];
};

export type BoardPair = {
  id: string;
  left: string;
  leftIsCode?: boolean;
  right: string;
  cardId: string;
  why: string;
};
export type RuleBoard = { id: string; title: string; summary: string; pairs: BoardPair[] };

export type TraceOption = { id: string; text: string; whyNot?: string };
export type TraceToken = { id: string; text: string };
export type TraceConstraint = { before: string; after: string; reason: string };
export type TraceCheckpoint = {
  id: string;
  /** Asked once the trace has shown this step (0-based). */
  afterStep: number;
  prompt: string;
  kind: string;
  options?: TraceOption[];
  correct?: string[];
  tokens?: TraceToken[];
  constraints?: TraceConstraint[];
  explanation: string;
};
export type TraceStep = { line: number; note: string; state: KnowledgeDiagram[] };
export type TraceInput = {
  id: string;
  label: string;
  code?: string[];
  steps: TraceStep[];
  checkpoints: TraceCheckpoint[];
};
export type TraceScenario = {
  id: string;
  title: string;
  summary: string;
  cardIds: string[];
  conceptId: string;
  primaryLessonId: string;
  relatedLessonIds?: string[];
  code: string[];
  inputs: TraceInput[];
  program?: string;
};

export type KnowledgeBundle = {
  schemaVersion: number;
  courseId: string;
  revision: string;
  toolchain: string;
  decks: KnowledgeDeck[];
  cards: KnowledgeCard[];
  boards: RuleBoard[];
  traces: TraceScenario[];
};

// MARK: - Routes

export const practicePath = "/practice";
export const cardsPath = "/practice/cards/go";
export const boardsPath = "/practice/connect-the-rules";
export const tracesPath = "/practice/trace-the-code";

/** go.deck.slices → slices. Deck IDs are stable, so the URL is too. */
export const deckSlug = (deckID: string) => deckID.split(".").slice(2).join(".");
export const deckURL = (deckID: string) => `${cardsPath}/${deckSlug(deckID)}`;
/** go.semantics.013 → go-semantics-013, the card's anchor on its topic page. */
export const cardAnchor = (cardID: string) => cardID.replaceAll(".", "-");
export const cardURL = (card: Pick<KnowledgeCard, "id" | "deckId">) =>
  `${deckURL(card.deckId)}#${cardAnchor(card.id)}`;
/** The three-digit number shown on a card, from its stable ID. */
export const cardNumber = (cardID: string) => cardID.split(".").at(-1) ?? "";
export const boardAnchor = (boardID: string) => boardID.toLowerCase();
export const boardURL = (boardID: string) => `${boardsPath}#${boardAnchor(boardID)}`;
export const traceSlug = (traceID: string) => traceID.toLowerCase();
export const traceURL = (traceID: string) => `${tracesPath}/${traceSlug(traceID)}`;

export const kindLabel = (kind: string) =>
  ({ predict: "Predict", explain: "Explain", debug: "Find the bug", contract: "Contract" })[
    kind
  ] ?? kind;
export const difficultyLabel = (difficulty: string) =>
  difficulty.charAt(0).toUpperCase() + difficulty.slice(1);

/** The day this document was assembled, from revisions such as 2026-12-07.1. */
export const revisionDay = (bundle: Pick<KnowledgeBundle, "revision">) =>
  /^\d{4}-\d{2}-\d{2}/.exec(bundle.revision)?.[0] ?? "2026-12-07";

export const cardsInDeck = (bundle: KnowledgeBundle, deckID: string) =>
  bundle.cards.filter((card) => card.deckId === deckID);

/**
 * Indexable practice pages. A topic without cards (or a game without content)
 * still has a route, but it is not offered to search until it has substance.
 */
export function practicePaths(bundle: KnowledgeBundle): string[] {
  return [
    practicePath,
    ...(bundle.cards.length ? [cardsPath] : []),
    ...bundle.decks
      .filter((deck) => cardsInDeck(bundle, deck.id).length)
      .map((deck) => deckURL(deck.id)),
    ...(bundle.boards.length ? [boardsPath] : []),
    ...(bundle.traces.length ? [tracesPath] : []),
    ...bundle.traces.map((trace) => traceURL(trace.id)),
  ];
}

// MARK: - Lesson links

/** What reviews a lesson: cards whose primary lesson it is, and the boards
 * and traces built on those cards or on the lesson itself. */
export function reviewForLesson(bundle: KnowledgeBundle, lessonID: string) {
  const cards = bundle.cards.filter((card) => card.primaryLessonId === lessonID);
  const ids = new Set(cards.map((card) => card.id));
  return {
    cards,
    boards: bundle.boards.filter((board) => board.pairs.some((pair) => ids.has(pair.cardId))),
    traces: bundle.traces.filter(
      (trace) =>
        trace.primaryLessonId === lessonID || trace.cardIds.some((id) => ids.has(id)),
    ),
  };
}

/** Every lesson ID the practice content links to, with where it is used. */
export function linkedLessons(bundle: KnowledgeBundle) {
  const links: { from: string; lessonID: string }[] = [];
  for (const card of bundle.cards)
    for (const lessonID of [card.primaryLessonId, ...card.relatedLessonIds])
      links.push({ from: card.id, lessonID });
  for (const trace of bundle.traces)
    for (const lessonID of [trace.primaryLessonId, ...(trace.relatedLessonIds ?? [])])
      links.push({ from: trace.id, lessonID });
  return links;
}

// MARK: - Verification

/** What the native fixture showed, in words, never more than it proved. */
export function verificationNote(card: KnowledgeCard, toolchain: string) {
  const go = toolchain.replace(/^go/, "Go ");
  const module = `go.mod language version go ${card.moduleGo}`;
  switch (card.verification) {
    case "PASS_NATIVE":
      return `Verified: the complete program ran with ${go} (${module}) and produced the expected output.`;
    case "EXPECTED_COMPILE_FAILURE":
      return `Verified: the complete program fails to compile with ${go} (${module}) for exactly this reason.`;
    case "EXPECTED_RUNTIME_PANIC":
      return `Verified: the complete program panics as described with ${go} (${module}).`;
    case "EXPECTED_RACE_REPORT":
      return `Verified: go run -race reports the data race with ${go} on a native platform.`;
    case "EXPLAIN_ONLY":
      return `Explanation only: ${card.explainReason ?? "no single program can demonstrate this rule honestly."}`;
    default:
      return `Checked with ${go}: ${card.verification}.`;
  }
}

// MARK: - Trace the Code judging

export type Verdict = { correct: true } | { correct: false; reason: string };

export function judgeChoice(optionID: string, checkpoint: TraceCheckpoint): Verdict {
  if (checkpoint.correct?.includes(optionID)) return { correct: true };
  const option = checkpoint.options?.find((o) => o.id === optionID);
  return {
    correct: false,
    reason: option?.whyNot ?? "That is not what happens at this point.",
  };
}

/**
 * Any ordering that respects every constraint is correct. The author's own
 * ordering has no special standing: a partial order has many valid
 * linearizations, and rejecting one of them would teach a false rule. The
 * same rules as TraceJudge in the app.
 */
export function judgeOrder(tokenIDs: string[], checkpoint: TraceCheckpoint): Verdict {
  const expected = new Set((checkpoint.tokens ?? []).map((t) => t.id));
  if (
    tokenIDs.length !== expected.size ||
    new Set(tokenIDs).size !== tokenIDs.length ||
    !tokenIDs.every((id) => expected.has(id))
  )
    return { correct: false, reason: "Place every event exactly once." };
  const position = new Map(tokenIDs.map((id, index) => [id, index]));
  for (const rule of checkpoint.constraints ?? []) {
    const before = position.get(rule.before);
    const after = position.get(rule.after);
    if (before === undefined || after === undefined) continue;
    if (before > after) return { correct: false, reason: rule.reason };
  }
  return { correct: true };
}

/** Every ordering of the items, for tests and for picking a starting order. */
export function permutations<T>(items: T[]): T[][] {
  if (items.length <= 1) return [items.slice()];
  return items.flatMap((item, index) =>
    permutations([...items.slice(0, index), ...items.slice(index + 1)]).map((rest) => [
      item,
      ...rest,
    ]),
  );
}

/** A starting order for an order checkpoint that is not already a solution,
 * when one exists, so the learner always has something to decide. */
export function startingOrder(checkpoint: TraceCheckpoint, random = Math.random): string[] {
  const ids = (checkpoint.tokens ?? []).map((t) => t.id);
  let order = ids;
  for (let attempt = 0; attempt < 24; attempt++) {
    order = shuffle(ids, random);
    if (!judgeOrder(order, checkpoint).correct) return order;
  }
  return order;
}

// MARK: - Connect the Rules

export function shuffle<T>(items: T[], random = Math.random): T[] {
  const out = items.slice();
  for (let i = out.length - 1; i > 0; i--) {
    const j = Math.floor(random() * (i + 1));
    [out[i], out[j]] = [out[j], out[i]];
  }
  return out;
}

/** The right column's order: shuffled again for every round, and never
 * leaving an answer beside its own prompt when another order exists. */
export function rightColumnOrder(pairIDs: string[], random = Math.random): string[] {
  let order = pairIDs;
  for (let attempt = 0; attempt < 40; attempt++) {
    order = shuffle(pairIDs, random);
    if (pairIDs.length < 2 || order.every((id, index) => id !== pairIDs[index])) return order;
  }
  return order;
}

/** Pairs connected without any wrong connection involving them. */
export function firstTryPairs(board: RuleBoard, missed: Iterable<string>) {
  const wrong = new Set(missed);
  return board.pairs.filter((pair) => !wrong.has(pair.id)).map((pair) => pair.id);
}

// MARK: - Cards practice (Again / Good in this browser)

export type CardMark = { good: number; again: number; last: "good" | "again"; at: string };

/** Cards marked Again last time first, then new cards, then the rest. */
export function practiceOrder(cardIDs: string[], marks: Record<string, CardMark | undefined>) {
  const rank = (id: string) => (marks[id]?.last === "again" ? 0 : marks[id] ? 2 : 1);
  return cardIDs
    .map((id, index) => ({ id, index }))
    .sort((a, b) => rank(a.id) - rank(b.id) || a.index - b.index)
    .map(({ id }) => id);
}

/** Again returns the card after a few others (or at the end of a short
 * session), never immediately. */
export const againGap = 3;
export function requeueAgain(queue: string[], position: number): string[] {
  const at = Math.min(queue.length, position + 1 + againGap);
  return [...queue.slice(0, at), queue[position], ...queue.slice(at)];
}
