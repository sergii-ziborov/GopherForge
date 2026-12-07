import raw from "@/content/knowledge-go.json";
import { lessonByID, lessonURL } from "@/lib/course";
import {
  cardsInDeck,
  deckSlug,
  type KnowledgeBundle,
  type KnowledgeCard,
  type KnowledgeDeck,
} from "@/lib/knowledge-core";

export * from "@/lib/knowledge-core";

/** The one reviewed document the app's Go course package also ships. */
export const knowledge = raw as unknown as KnowledgeBundle;

export const cardByID = new Map(knowledge.cards.map((card) => [card.id, card]));
export const deckByID = new Map(knowledge.decks.map((deck) => [deck.id, deck]));
export const deckBySlug = new Map(knowledge.decks.map((deck) => [deckSlug(deck.id), deck]));
export const deckCards = (deck: KnowledgeDeck) => cardsInDeck(knowledge, deck.id);

/**
 * The first native build whose Learn tab includes Practice & Review, once it
 * is on the App Store. Until then the site describes the app feature as
 * coming, not as available.
 */
export const appPracticeSince: string | null = null;

/** Lesson title and URL for a lesson the content links to. The content
 * tests prove every ID resolves; an unknown ID renders no link. */
export function lessonLink(id: string) {
  const lesson = lessonByID.get(id);
  return lesson ? { id, title: lesson.title, href: lessonURL(id) } : null;
}

/**
 * Search titles and descriptions per topic, written for what people look for
 * (slice aliasing, typed nil, defer evaluation…). A deck without an entry
 * falls back to its own title and summary.
 */
const deckSearch: Record<string, { title: string; description: string }> = {
  "go.deck.values": {
    title: "Go zero values, constants, overflow and scope",
    description:
      "Practice Go zero values, uint8 wraparound, untyped constants, integer division, defined types, := redeclaration, shadowing and struct comparability.",
  },
  "go.deck.slices": {
    title: "Go slices: aliasing, append and capacity",
    description:
      "Practice Go slice aliasing: shared backing arrays, append within capacity, full slice expressions, len vs cap, copy, retained buffers and slices.Clone.",
  },
  "go.deck.strings-maps": {
    title: "Go strings, UTF-8 and map lookup",
    description:
      "Practice Go strings and maps: bytes vs runes, range over UTF-8, invalid bytes, nil map reads, comma-ok lookup, iteration order and map aliasing.",
  },
  "go.deck.interfaces": {
    title: "Go interfaces: typed nil, method sets and assertions",
    description:
      "Practice Go interfaces: why a typed nil is not a nil interface, nil errors, method sets, pointer receivers, type assertions and method values.",
  },
  "go.deck.control": {
    title: "Go defer evaluation, recover and range loop variables",
    description:
      "Practice Go defer: argument evaluation, closures, LIFO order, named results, recover rules and the Go 1.22 per-iteration range loop variables.",
  },
  "go.deck.generics": {
    title: "Go generics: constraints, comparable and generic methods",
    description:
      "Practice Go generics: ~int constraints, type inference, comparable, constraint interfaces, Go 1.27 generic methods and range-over-function iterators.",
  },
  "go.deck.errors-io": {
    title: "Go errors.Is and errors.As, io.Reader and context",
    description:
      "Practice Go error wrapping with %w, errors.Is, errors.As and errors.Join, io.Reader data with EOF, bufio.Scanner buffers and context cancellation.",
  },
  "go.deck.channels": {
    title: "Go channels: close semantics, select and goroutines",
    description:
      "Practice Go channels: nil channels, close and drain, send on closed channel, range over channels, select fairness and default, and WaitGroup.Add.",
  },
  "go.deck.memory": {
    title: "Go memory model, data races and sync",
    description:
      "Practice the Go memory model: happens-before, why sleep is not synchronization, data races, sync.Mutex copies, sync.Once, atomics and sync.Pool.",
  },
  "go.deck.stdlib": {
    title: "Go encoding/json, net/http and time semantics",
    description:
      "Practice standard-library contracts: JSON nil vs empty slices, omitempty, numbers in any, unknown fields, HTTP status errors, LimitReader and time.Equal.",
  },
};

export function deckSearchCopy(deck: KnowledgeDeck) {
  const count = deckCards(deck).length;
  const base = deckSearch[deck.id] ?? {
    title: `Go ${deck.title.toLowerCase()}`,
    description: `Practice Go: ${deck.summary}`,
  };
  return {
    title: `${base.title} — ${count} practice ${count === 1 ? "card" : "cards"}`,
    description: base.description,
  };
}

/** Topic and lesson links a card needs on any page. */
export function cardLinks(card: KnowledgeCard) {
  return {
    lesson: lessonLink(card.primaryLessonId),
    related: card.relatedLessonIds.map(lessonLink).filter((l) => l !== null),
    deck: deckByID.get(card.deckId),
  };
}
