"use client";
import { useEffect, useLayoutEffect, useRef, useState, type ReactNode } from "react";
import { firstTryPairs, rightColumnOrder, type RuleBoard } from "@/lib/knowledge-core";
import { readPractice, updatePractice, type BoardMark } from "@/lib/practice-progress";
import { InlineCode, plainText } from "./InlineCode";

export type BoardCardLink = {
  title: string;
  href: string;
  lesson?: { title: string; href: string };
};
type Side = "left" | "right";
type Line = { id: string; x1: number; y1: number; x2: number; y2: number };

/**
 * Connect the Rules in the browser: tap a tile on either side, then its
 * partner. Pairs are judged by stable pair IDs, never by text or position.
 * A wrong pair flashes and stays editable; there is no timer. Without
 * JavaScript the server-rendered answer key (children) is the whole board.
 */
export function RuleBoardGame({
  board,
  cards,
  next,
  children,
}: {
  board: RuleBoard;
  cards: Record<string, BoardCardLink>;
  next?: { href: string; title: string };
  children: ReactNode;
}) {
  const [order, setOrder] = useState<string[] | null>(null);
  const [selected, setSelected] = useState<{ side: Side; id: string } | null>(null);
  const [matched, setMatched] = useState<string[]>([]);
  const [missed, setMissed] = useState<string[]>([]);
  const [wrong, setWrong] = useState<{ left: string; right: string } | null>(null);
  const [message, setMessage] = useState("");
  const [previous, setPrevious] = useState<BoardMark | null>(null);
  const [lines, setLines] = useState<Line[]>([]);
  const gridRef = useRef<HTMLDivElement>(null);
  const tiles = useRef(new Map<string, HTMLButtonElement>());
  const flash = useRef<ReturnType<typeof setTimeout>>(undefined);
  const pairs = board.pairs;
  const pair = (id: string) => pairs.find((p) => p.id === id)!;
  const complete = order !== null && matched.length === pairs.length;

  useEffect(() => {
    setOrder(rightColumnOrder(pairs.map((p) => p.id)));
    setPrevious(readPractice().boards[board.id] ?? null);
    return () => clearTimeout(flash.current);
  }, [board.id, pairs]);

  // Connector lines are decoration; the numbered check marks carry the same
  // information for every reader.
  useLayoutEffect(() => {
    const grid = gridRef.current;
    if (!grid) return;
    const measure = () => {
      const g = grid.getBoundingClientRect();
      setLines(
        matched.flatMap((id) => {
          const l = tiles.current.get(`left:${id}`)?.getBoundingClientRect();
          const r = tiles.current.get(`right:${id}`)?.getBoundingClientRect();
          return l && r
            ? [
                {
                  id,
                  x1: l.right - g.left,
                  y1: l.top + l.height / 2 - g.top,
                  x2: r.left - g.left,
                  y2: r.top + r.height / 2 - g.top,
                },
              ]
            : [];
        }),
      );
    };
    measure();
    const observer = new ResizeObserver(measure);
    observer.observe(grid);
    return () => observer.disconnect();
  }, [matched, order]);

  useEffect(() => {
    if (!complete) return;
    const result: BoardMark = {
      at: new Date().toISOString(),
      firstTry: firstTryPairs(board, missed).length,
      total: pairs.length,
      missed: missed.slice(0, 10),
    };
    updatePractice((p) => {
      p.boards[board.id] = result;
    });
    // Saved once per completed round.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [complete]);

  function pick(side: Side, id: string) {
    if (matched.includes(id)) return;
    if (!selected || selected.side === side) {
      const same = selected?.side === side && selected.id === id;
      setSelected(same ? null : { side, id });
      setMessage(
        same
          ? ""
          : `Selected “${plainText(side === "left" ? pair(id).left : pair(id).right)}”. Now choose its partner on the other side.`,
      );
      return;
    }
    const left = side === "left" ? id : selected.id;
    const right = side === "right" ? id : selected.id;
    setSelected(null);
    if (left === right) {
      const done = matched.length + 1 === pairs.length;
      setMatched([...matched, id]);
      setMessage(
        `Connected: “${plainText(pair(left).left)}” → “${plainText(pair(right).right)}”.${done ? " Board complete." : ""}`,
      );
      return;
    }
    setMissed((m) => [...new Set([...m, left, right])]);
    setWrong({ left, right });
    setMessage(`Not a pair: “${plainText(pair(left).left)}” does not lead to “${plainText(pair(right).right)}”. Try another tile.`);
    clearTimeout(flash.current);
    flash.current = setTimeout(() => setWrong(null), 900);
  }

  function replay() {
    setOrder(rightColumnOrder(pairs.map((p) => p.id)));
    setSelected(null);
    setMatched([]);
    setMissed([]);
    setWrong(null);
    setMessage("");
    setPrevious(readPractice().boards[board.id] ?? null);
  }

  if (!order) return <>{children}</>;

  const tile = (side: Side, id: string) => {
    const p = pair(id);
    const number = matched.indexOf(id) + 1;
    const isWrong = wrong && (side === "left" ? wrong.left === id : wrong.right === id);
    const isSelected = selected?.side === side && selected.id === id;
    return (
      <li key={id}>
        <button
          type="button"
          ref={(el) => {
            if (el) tiles.current.set(`${side}:${id}`, el);
            else tiles.current.delete(`${side}:${id}`);
          }}
          className={[
            "rule-tile",
            isSelected ? "is-selected" : "",
            number ? "is-matched" : "",
            isWrong ? "is-wrong" : "",
          ].join(" ")}
          aria-pressed={number ? undefined : isSelected}
          aria-disabled={number ? true : undefined}
          onClick={() => pick(side, id)}
        >
          {side === "left" && p.leftIsCode ? (
            <code>{plainText(p.left)}</code>
          ) : (
            <span>
              <InlineCode text={side === "left" ? p.left : p.right} />
            </span>
          )}
          {number ? (
            <span className="rule-badge">
              <span aria-hidden="true">✓</span> pair {number}
            </span>
          ) : null}
        </button>
      </li>
    );
  };

  const firstTry = firstTryPairs(board, missed);
  const review = pairs.filter((p) => missed.includes(p.id)).slice(0, 2);
  return (
    <div className="rule-game">
      <p className="small-note">
        {previous
          ? `Last time in this browser: ${previous.firstTry} of ${previous.total} pairs on the first try.`
          : "Tap a tile, then its partner on the other side. Start on either side."}
      </p>
      <div className="rule-columns" ref={gridRef}>
        <svg className="rule-lines" aria-hidden="true">
          {lines.map((l) => (
            <line key={l.id} x1={l.x1} y1={l.y1} x2={l.x2} y2={l.y2} />
          ))}
        </svg>
        <ul className="rule-column" aria-label={`${board.title}: conditions`}>
          {pairs.map((p) => tile("left", p.id))}
        </ul>
        <ul className="rule-column" aria-label={`${board.title}: consequences`}>
          {order.map((id) => tile("right", id))}
        </ul>
      </div>
      <p className="rule-message" role="status">
        {message}
      </p>
      {matched.length ? (
        <ol className="rule-connected">
          {matched.map((id) => {
            const p = pair(id);
            const card = cards[p.cardId];
            return (
              <li key={id}>
                <p>
                  {p.leftIsCode ? <code>{plainText(p.left)}</code> : <InlineCode text={p.left} />} →{" "}
                  <InlineCode text={p.right} />
                </p>
                <details>
                  <summary>Why?</summary>
                  <p>
                    <InlineCode text={p.why} />
                  </p>
                  {card ? (
                    <p className="small-note">
                      Card: <a href={card.href}>{card.title}</a>
                      {card.lesson ? (
                        <>
                          {" "}
                          · Lesson: <a href={card.lesson.href}>{card.lesson.title}</a>
                        </>
                      ) : null}
                    </p>
                  ) : null}
                </details>
              </li>
            );
          })}
        </ol>
      ) : null}
      {complete ? (
        <div className="rule-summary" aria-live="polite">
          <p className="eyebrow">BOARD COMPLETE</p>
          <p>
            <strong>
              First try: {firstTry.length} of {pairs.length} pairs.
            </strong>{" "}
            Completed: {pairs.length} of {pairs.length}.{" "}
            {firstTry.length < pairs.length
              ? "Pairs found after a wrong connection count as completed, not as known."
              : "Every pair connected without a wrong try."}
          </p>
          {review.length ? (
            <ul>
              {review.map((p) => {
                const card = cards[p.cardId];
                return card ? (
                  <li key={p.id}>
                    Review <a href={card.href}>{card.title}</a>
                    {card.lesson ? (
                      <>
                        {" "}
                        or read <a href={card.lesson.href}>{card.lesson.title}</a>
                      </>
                    ) : null}
                  </li>
                ) : null;
              })}
            </ul>
          ) : null}
          <p className="rule-summary-actions">
            <button type="button" className="button secondary" onClick={replay}>
              Play again
            </button>
            {next ? (
              <a className="button" href={next.href}>
                Next: {next.title} →
              </a>
            ) : null}
          </p>
        </div>
      ) : null}
      <details className="rule-key">
        <summary>Answer key and explanations</summary>
        {children}
      </details>
    </div>
  );
}
