// Practice & Review results on the web: kept in this browser only, separate
// from lesson progress and from the app. Nothing is sent anywhere.
import type { CardMark } from "./knowledge-core.ts";

export const practiceKey = "gopherforge.practice.v1";

export type BoardMark = { at: string; firstTry: number; total: number; missed: string[] };
export type TraceMark = { at: string; input: string; firstTry: number; total: number };
export type PracticeProgress = {
  version: 1;
  cards: Record<string, CardMark>;
  boards: Record<string, BoardMark>;
  traces: Record<string, TraceMark>;
};

const limit = 1000;
const empty = (): PracticeProgress => ({ version: 1, cards: {}, boards: {}, traces: {} });
const isRecord = (value: unknown): value is Record<string, unknown> =>
  typeof value === "object" && value !== null && !Array.isArray(value);
const count = (value: unknown) =>
  typeof value === "number" && Number.isFinite(value) ? Math.max(0, Math.floor(value)) : 0;
const text = (value: unknown) => (typeof value === "string" ? value.slice(0, 64) : "");

function entries<T>(value: unknown, read: (v: Record<string, unknown>) => T | null) {
  const out: Record<string, T> = {};
  if (!isRecord(value)) return out;
  for (const [key, item] of Object.entries(value).slice(0, limit)) {
    const parsed = isRecord(item) ? read(item) : null;
    if (parsed && /^[A-Za-z0-9.\-]{1,64}$/.test(key)) out[key] = parsed;
  }
  return out;
}

/** Reads and sanitizes stored practice results; unreadable data is ignored. */
export function parsePracticeProgress(raw: string | null): PracticeProgress {
  try {
    const value: unknown = JSON.parse(raw ?? "null");
    if (!isRecord(value) || value.version !== 1) return empty();
    return {
      version: 1,
      cards: entries(value.cards, (v) =>
        v.last === "good" || v.last === "again"
          ? { good: count(v.good), again: count(v.again), last: v.last, at: text(v.at) }
          : null,
      ),
      boards: entries(value.boards, (v) => ({
        at: text(v.at),
        firstTry: count(v.firstTry),
        total: count(v.total),
        missed: Array.isArray(v.missed) ? v.missed.filter((x) => typeof x === "string").slice(0, 10) : [],
      })),
      traces: entries(value.traces, (v) => ({
        at: text(v.at),
        input: text(v.input),
        firstTry: count(v.firstTry),
        total: count(v.total),
      })),
    };
  } catch {
    return empty();
  }
}

export function readPractice(): PracticeProgress {
  try {
    return parsePracticeProgress(localStorage.getItem(practiceKey));
  } catch {
    return empty();
  }
}

/** Applies a change and stores it; false when browser storage is unavailable. */
export function updatePractice(change: (p: PracticeProgress) => void): boolean {
  const progress = readPractice();
  change(progress);
  try {
    localStorage.setItem(practiceKey, JSON.stringify(progress));
    return true;
  } catch {
    return false;
  }
}

export function markCard(progress: PracticeProgress, id: string, rating: "good" | "again") {
  const previous = progress.cards[id];
  progress.cards[id] = {
    good: (previous?.good ?? 0) + (rating === "good" ? 1 : 0),
    again: (previous?.again ?? 0) + (rating === "again" ? 1 : 0),
    last: rating,
    at: new Date().toISOString(),
  };
}
