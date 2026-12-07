import type { Metadata } from "next";
import Link from "next/link";
import { pageMetadata } from "@/lib/page-metadata";
import {
  boardsPath,
  cardNumber,
  cardURL,
  deckCards,
  deckURL,
  knowledge,
  practicePath,
  tracesPath,
} from "@/lib/knowledge";

const { cards, decks, toolchain } = knowledge;
const go = toolchain.replace(/^go/, "Go ");
const checked = (status: string) => cards.filter((c) => c.verification === status).length;
// "77 produce the shown output", "1 explains a contract": one phrase per
// verification status that occurs, with the verb agreeing with the count.
const outcomes: [string, string, string][] = [
  ["PASS_NATIVE", "produces the shown output", "produce the shown output"],
  ["EXPECTED_COMPILE_FAILURE", "fails to compile for the stated reason", "fail to compile for the stated reason"],
  ["EXPECTED_RUNTIME_PANIC", "panics as described", "panic as described"],
  ["EXPECTED_RACE_REPORT", "is reported by the race detector", "are reported by the race detector"],
];
const ran = outcomes
  .filter(([status]) => checked(status))
  .map(([status, one, many]) => `${checked(status)} ${checked(status) === 1 ? one : many}`);
const explained = checked("EXPLAIN_ONLY");
const verificationSummary = [
  ran.length
    ? `Every card with a program was checked by running a complete version with ${go}: ${ran.join(", ")}.`
    : "",
  explained
    ? `${explained} ${explained === 1 ? "explains a contract" : "explain contracts"} no single run can prove.`
    : "",
  "Language rules, standard-library contracts and implementation behaviour are kept apart.",
]
  .filter(Boolean)
  .join(" ");

export const metadata: Metadata = {
  ...pageMetadata(
    "/practice/cards/go",
    `Go Semantics: ${cards.length} practice cards on the rules that surprise`,
    `Free Go practice cards in ${decks.length} topics: slices and aliasing, typed nil interfaces, defer, range loop variables, generics, errors, channels, the memory model and the standard library.`,
  ),
  ...(cards.length ? {} : { robots: { index: false, follow: true } }),
};

export default function GoSemantics() {
  return (
    <section className="page practice-page">
      <nav className="back-row" aria-label="Breadcrumb">
        <Link href={practicePath} className="back">
          ← Practice & Review
        </Link>
      </nav>
      <header className="page-intro">
        <p className="eyebrow">CARDS · GO SEMANTICS</p>
        <h1>
          Go Semantics. <em>{cards.length} cards on the rules that surprise.</em>
        </h1>
        <p>
          Each card asks one thing about real Go: what a short program prints, whether it
          compiles, or what a contract promises. The answer gives the exact reason, a fix where
          there is one, and the lesson that teaches it. Pick a topic and answer in your head
          before you open each card.
        </p>
        <p className="availability">{verificationSummary}</p>
      </header>
      <ol className="practice-topics">
        {decks.map((deck) => {
          const inDeck = deckCards(deck);
          return (
            <li key={deck.id}>
              <span className="direction-number">{String(deck.number).padStart(2, "0")}</span>
              <div>
                <h2>
                  {inDeck.length ? <Link href={deckURL(deck.id)}>{deck.title}</Link> : deck.title}
                </h2>
                <p>{deck.summary}</p>
                {inDeck.length ? (
                  <>
                    <p className="practice-topic-cards">
                      {inDeck.slice(0, 4).map((card, index) => (
                        <span key={card.id}>
                          {index ? " · " : ""}
                          <Link href={cardURL(card)}>
                            #{cardNumber(card.id)} {card.title}
                          </Link>
                        </span>
                      ))}
                      {inDeck.length > 4 ? ` · and ${inDeck.length - 4} more` : ""}
                    </p>
                    <Link className="text-link" href={deckURL(deck.id)}>
                      Practice {inDeck.length} {inDeck.length === 1 ? "card" : "cards"} →
                    </Link>
                  </>
                ) : (
                  <p className="small-note">These cards are still in review.</p>
                )}
              </div>
            </li>
          );
        })}
      </ol>
      <aside className="agent-study-callout">
        <p className="eyebrow">PLAY WITH THE SAME RULES</p>
        <p>
          <Link href={boardsPath}>Connect the Rules</Link> pairs conditions with consequences;{" "}
          <Link href={tracesPath}>Trace the Code</Link> steps through programs state by state.
          Both are built on these cards.
        </p>
      </aside>
    </section>
  );
}
