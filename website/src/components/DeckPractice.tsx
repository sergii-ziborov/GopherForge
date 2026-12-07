"use client";
import { Children, useEffect, useRef, useState, type ReactNode } from "react";
import { practiceOrder, requeueAgain, type CardMark } from "@/lib/knowledge-core";
import { markCard, readPractice, updatePractice } from "@/lib/practice-progress";

type Item = { id: string; title: string; anchor: string };
type Rating = "good" | "again";
type Snapshot = {
  queue: string[];
  position: number;
  firstTry: Record<string, Rating>;
  id: string;
  previous: CardMark | undefined;
};
type Session = {
  queue: string[];
  position: number;
  firstTry: Record<string, Rating>;
  history: Snapshot[];
  done: boolean;
};

/**
 * Progressive enhancement for a topic page. Without JavaScript every card is
 * already in the page with its answer behind a native disclosure. With it,
 * the reader can open or close all answers, or practice one card at a time:
 * flip, then rate Again or Good. Ratings stay in this browser.
 */
export function DeckPractice({ items, children }: { items: Item[]; children: ReactNode }) {
  const nodes = Children.toArray(children);
  const [mounted, setMounted] = useState(false);
  const [session, setSession] = useState<Session | null>(null);
  const [revealed, setRevealed] = useState(false);
  const [marks, setMarks] = useState<Record<string, CardMark>>({});
  const [message, setMessage] = useState("");
  const [returnTo, setReturnTo] = useState<string | null>(null);
  const phase = session ? (session.done ? "done" : "practice") : "browse";
  const listRef = useRef<HTMLDivElement>(null);
  const panelRef = useRef<HTMLElement>(null);
  const flipRef = useRef<HTMLButtonElement>(null);

  useEffect(() => {
    setMounted(true);
    setMarks(readPractice().cards);
  }, []);

  // A practice card reports its own disclosure, so opening it by tapping the
  // summary and by pressing Flip are the same action.
  useEffect(() => {
    const panel = panelRef.current;
    if (!panel) return;
    const onToggle = (event: Event) => {
      const target = event.target as HTMLElement;
      if (target instanceof HTMLDetailsElement && target.classList.contains("card-answer"))
        setRevealed(target.open);
    };
    panel.addEventListener("toggle", onToggle, true);
    return () => panel.removeEventListener("toggle", onToggle, true);
  }, [phase]);

  const turn = session ? `${session.position}.${session.history.length}` : "";
  useEffect(() => {
    if (!session || session.done) return;
    setRevealed(false);
    flipRef.current?.focus({ preventScroll: true });
  }, [turn]); // eslint-disable-line react-hooks/exhaustive-deps

  useEffect(() => {
    if (session || !returnTo) return;
    document.getElementById(returnTo)?.scrollIntoView({ block: "start" });
    setReturnTo(null);
  }, [session, returnTo]);

  const ids = items.map((item) => item.id);
  const nodeFor = (id: string) => nodes[ids.indexOf(id)];
  const titleFor = (id: string) => items.find((item) => item.id === id)?.title ?? id;

  function start() {
    const stored = readPractice().cards;
    setMarks(stored);
    setSession({
      queue: practiceOrder(ids, stored),
      position: 0,
      firstTry: {},
      history: [],
      done: false,
    });
    setMessage("");
    requestAnimationFrame(() => panelRef.current?.scrollIntoView({ block: "start" }));
  }

  function exit(anchor?: string) {
    setSession(null);
    setMarks(readPractice().cards);
    setReturnTo(anchor ?? null);
  }

  function flip() {
    const details = panelRef.current?.querySelector<HTMLDetailsElement>(
      ".practice-card details.card-answer",
    );
    if (details) details.open = !details.open;
  }

  function rate(rating: Rating) {
    if (!session || session.done || !revealed) return;
    const id = session.queue[session.position];
    const previous = readPractice().cards[id];
    const saved = updatePractice((p) => markCard(p, id, rating));
    const queue = rating === "again" ? requeueAgain(session.queue, session.position) : session.queue;
    const position = session.position + 1;
    setSession({
      queue,
      position,
      firstTry: { [id]: rating, ...session.firstTry },
      history: [
        ...session.history,
        { queue: session.queue, position: session.position, firstTry: session.firstTry, id, previous },
      ],
      done: position >= queue.length,
    });
    setMessage(
      !saved
        ? "Browser storage is unavailable, so this session is not saved."
        : rating === "again"
          ? `“${titleFor(id)}” comes back after a few cards.`
          : `“${titleFor(id)}” marked Good.`,
    );
  }

  function undo() {
    const last = session?.history.at(-1);
    if (!session || !last) return;
    updatePractice((p) => {
      if (last.previous) p.cards[last.id] = last.previous;
      else delete p.cards[last.id];
    });
    setSession({
      queue: last.queue,
      position: last.position,
      firstTry: last.firstTry,
      history: session.history.slice(0, -1),
      done: false,
    });
    setMessage(`Rating for “${titleFor(last.id)}” undone.`);
  }

  function setAll(open: boolean) {
    listRef.current
      ?.querySelectorAll<HTMLDetailsElement>("details.card-answer")
      .forEach((details) => (details.open = open));
  }

  if (session?.done) {
    const first = Object.entries(session.firstTry);
    const good = first.filter(([, r]) => r === "good").length;
    const again = first.filter(([, r]) => r === "again").map(([id]) => id);
    return (
      <section className="practice-session practice-done" ref={panelRef} aria-live="polite">
        <p className="eyebrow">SESSION COMPLETE</p>
        <h2>
          {good} of {first.length} <em>Good on the first try.</em>
        </h2>
        <p>
          Cards rated Again came back later in the session; they count as practised, not as known.
          The next session here starts with them.
        </p>
        {again.length ? (
          <ul className="practice-again">
            {again.map((id) => {
              const item = items.find((x) => x.id === id);
              return (
                <li key={id}>
                  <a
                    href={`#${item?.anchor}`}
                    onClick={(event) => {
                      event.preventDefault();
                      exit(item?.anchor);
                    }}
                  >
                    Read “{titleFor(id)}” again
                  </a>
                </li>
              );
            })}
          </ul>
        ) : null}
        <div className="practice-actions">
          <button type="button" className="button" onClick={start}>
            Practice again
          </button>
          <button type="button" className="button secondary" onClick={() => exit()}>
            Back to all cards
          </button>
          <button type="button" className="text-button" onClick={undo}>
            Undo last rating
          </button>
        </div>
        <p className="small-note">
          Saved only in this browser. No account, nothing sent to a server.
        </p>
      </section>
    );
  }

  if (session) {
    const id = session.queue[session.position];
    const answered = Object.keys(session.firstTry).length;
    return (
      <section className="practice-session" ref={panelRef} aria-label="Practice session">
        <div className="practice-status">
          <p>
            <strong>
              Card {session.position + 1} of {session.queue.length}
            </strong>{" "}
            · {answered} of {ids.length} rated
          </p>
          <button type="button" className="text-button" onClick={() => exit()}>
            Exit practice
          </button>
        </div>
        <progress value={session.position} max={session.queue.length} aria-hidden="true" />
        <div className="practice-card" key={turn}>
          {nodeFor(id)}
        </div>
        <div className="practice-actions">
          <button type="button" className="button secondary" ref={flipRef} onClick={flip}>
            {revealed ? "Flip back" : "Flip to answer"}
          </button>
          <button
            type="button"
            className="button secondary rate-again"
            onClick={() => rate("again")}
            disabled={!revealed}
          >
            ← Again
          </button>
          <button
            type="button"
            className="button rate-good"
            onClick={() => rate("good")}
            disabled={!revealed}
          >
            Good →
          </button>
          {session.history.length ? (
            <button type="button" className="text-button" onClick={undo}>
              Undo
            </button>
          ) : null}
        </div>
        <p className="small-note" role="status">
          {message ||
            (revealed
              ? "Again brings the card back after a few others. Good moves on."
              : "Answer in your head, then flip. You can rate once the answer is open.")}
        </p>
      </section>
    );
  }

  const rated = ids.filter((id) => marks[id]);
  const again = rated.filter((id) => marks[id].last === "again").length;
  return (
    <div className="deck-practice">
      {mounted ? (
        <div className="deck-toolbar">
          <button type="button" className="button" onClick={start}>
            Practice {ids.length === 1 ? "this card" : `these ${ids.length} cards`}
          </button>
          <button type="button" className="button secondary" onClick={() => setAll(true)}>
            Show all answers
          </button>
          <button type="button" className="button secondary" onClick={() => setAll(false)}>
            Hide all answers
          </button>
          <p className="small-note">
            {rated.length
              ? `In this browser: ${rated.length} of ${ids.length} rated, ${again} marked Again last time. They come first.`
              : "Practice one card at a time: flip, then rate Again or Good. Saved in this browser only."}
          </p>
        </div>
      ) : null}
      <div className="knowledge-list" ref={listRef}>
        {nodes}
      </div>
    </div>
  );
}
