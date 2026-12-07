import type { Metadata } from "next";
import Link from "next/link";
import { pageMetadata } from "@/lib/page-metadata";
import { RuleBoardGame, type BoardCardLink } from "@/components/RuleBoardGame";
import { BoardKey } from "@/components/PracticeStatic";
import {
  boardAnchor,
  boardsPath,
  cardByID,
  cardNumber,
  cardURL,
  cardsPath,
  knowledge,
  lessonLink,
  practicePath,
  tracesPath,
} from "@/lib/knowledge";

const { boards } = knowledge;
const pairCount = boards.reduce((n, b) => n + b.pairs.length, 0);

export const metadata: Metadata = {
  ...pageMetadata(
    boardsPath,
    "Connect the Rules: Go matching boards on slices, interfaces and channels",
    `Match Go conditions to their consequences on ${boards.length || "a set of"} boards: values, slice aliasing, maps and UTF-8, typed nil, defer, generics, errors, channels, sync and JSON. Free, no account.`,
  ),
  ...(boards.length ? {} : { robots: { index: false, follow: true } }),
};

export default function ConnectTheRules() {
  return (
    <section className="page practice-page">
      <nav className="back-row" aria-label="Breadcrumb">
        <Link href={practicePath} className="back">
          ← Practice & Review
        </Link>
      </nav>
      <header className="page-intro">
        <p className="eyebrow">CONNECT THE RULES</p>
        <h1>
          Connect the Rules. <em>Match each condition to what follows.</em>
        </h1>
        <p>
          Every board has a column of conditions, code fragments or symptoms and a column of
          consequences. Each tile has exactly one partner. Tap a tile on either side, then its
          partner: a correct pair locks with a check mark, a wrong pair flashes and stays open to
          try again. Open Why? on a connected pair for the exact reason and the card behind it.
        </p>
        <p className="availability">
          {boards.length
            ? `${boards.length} boards, ${pairCount} pairs. `
            : "The boards are in review and appear here once they are checked. "}
          There is no timer and no score for speed. The result counts pairs found on the first try
          separately from pairs found after a wrong connection. Results are saved only in this
          browser. Without JavaScript, each board shows its pairs and explanations as text.
        </p>
      </header>
      {boards.length ? (
        <nav className="practice-toc" aria-label="Boards">
          {boards.map((board) => (
            <a key={board.id} href={`#${boardAnchor(board.id)}`}>
              <small>{board.id}</small> {board.title}
            </a>
          ))}
        </nav>
      ) : null}
      {boards.map((board, index) => {
        const cards: Record<string, BoardCardLink> = {};
        for (const pair of board.pairs) {
          const card = cardByID.get(pair.cardId);
          if (!card) continue;
          const lesson = lessonLink(card.primaryLessonId);
          cards[card.id] = {
            title: `#${cardNumber(card.id)} ${card.title}`,
            href: cardURL(card),
            ...(lesson ? { lesson: { title: lesson.title, href: lesson.href } } : {}),
          };
        }
        const next = boards[index + 1];
        return (
          <section
            className="rule-board"
            id={boardAnchor(board.id)}
            key={board.id}
            aria-labelledby={`${boardAnchor(board.id)}-title`}
          >
            <p className="eyebrow">
              BOARD {board.id} · {board.pairs.length} PAIRS
            </p>
            <h2 id={`${boardAnchor(board.id)}-title`}>{board.title}</h2>
            <p>{board.summary}</p>
            <RuleBoardGame
              board={board}
              cards={cards}
              next={next ? { href: `#${boardAnchor(next.id)}`, title: next.title } : undefined}
            >
              <BoardKey board={board} />
            </RuleBoardGame>
          </section>
        );
      })}
      <aside className="agent-study-callout">
        <p className="eyebrow">THE SAME RULES, OTHER WAYS</p>
        <p>
          Every pair comes from a <Link href={cardsPath}>Go Semantics card</Link> with a checked
          program. <Link href={tracesPath}>Trace the Code</Link> steps through the state behind
          several of them.
        </p>
      </aside>
    </section>
  );
}
