import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import { pageMetadata } from "@/lib/page-metadata";
import { DeckPractice } from "@/components/DeckPractice";
import { KnowledgeCardView, referenceLabel } from "@/components/KnowledgeCard";
import {
  boardURL,
  cardAnchor,
  cardNumber,
  cardsPath,
  deckBySlug,
  deckCards,
  deckSearchCopy,
  deckSlug,
  deckURL,
  knowledge,
  lessonLink,
  traceURL,
} from "@/lib/knowledge";

export const dynamicParams = false;
export function generateStaticParams() {
  return knowledge.decks.map((deck) => ({ topic: deckSlug(deck.id) }));
}

export async function generateMetadata({
  params,
}: {
  params: Promise<{ topic: string }>;
}): Promise<Metadata> {
  const { topic } = await params;
  const deck = deckBySlug.get(topic);
  if (!deck) return { title: "Topic not found" };
  const { title, description } = deckSearchCopy(deck);
  return {
    ...pageMetadata(deckURL(deck.id), title, description),
    ...(deckCards(deck).length ? {} : { robots: { index: false, follow: true } }),
  };
}

export default async function Topic({ params }: { params: Promise<{ topic: string }> }) {
  const { topic } = await params;
  const deck = deckBySlug.get(topic);
  if (!deck) notFound();
  const cards = deckCards(deck);
  const ids = new Set(cards.map((card) => card.id));
  const lessons = [...new Set(cards.map((card) => card.primaryLessonId))]
    .map((id) => ({ link: lessonLink(id), count: cards.filter((c) => c.primaryLessonId === id).length }))
    .filter((l) => l.link !== null);
  const boards = knowledge.boards.filter((b) => b.pairs.some((p) => ids.has(p.cardId)));
  const traces = knowledge.traces.filter((t) => t.cardIds.some((id) => ids.has(id)));
  const withCards = knowledge.decks.filter((d) => deckCards(d).length);
  const index = withCards.findIndex((d) => d.id === deck.id);
  const prev = index > 0 ? withCards[index - 1] : undefined;
  const next = index >= 0 ? withCards[index + 1] : undefined;
  return (
    <section className="page practice-page practice-topic">
      <nav className="back-row" aria-label="Breadcrumb">
        <Link href={cardsPath} className="back">
          ← Go Semantics
        </Link>
      </nav>
      <header className="page-intro">
        <p className="eyebrow">
          GO SEMANTICS · TOPIC {String(deck.number).padStart(2, "0")} OF{" "}
          {String(knowledge.decks.length).padStart(2, "0")}
        </p>
        <h1>{deck.title}</h1>
        <p>{deck.summary}</p>
        <p>
          {cards.length
            ? `${cards.length} ${cards.length === 1 ? "card" : "cards"}. Read the question and the code, decide on your answer, then open the card for the result, the reason and the lesson behind it.`
            : "The cards for this topic are still in review and appear here once they are checked."}
        </p>
      </header>
      {cards.length ? (
        <>
          <nav className="practice-toc" aria-label="Cards in this topic">
            {cards.map((card) => (
              <a key={card.id} href={`#${cardAnchor(card.id)}`}>
                <small>#{cardNumber(card.id)}</small> {card.title}
              </a>
            ))}
          </nav>
          <DeckPractice
            items={cards.map((card) => ({
              id: card.id,
              title: card.title,
              anchor: cardAnchor(card.id),
            }))}
          >
            {cards.map((card) => (
              <KnowledgeCardView card={card} key={card.id} />
            ))}
          </DeckPractice>
        </>
      ) : null}
      {lessons.length ? (
        <section className="related" aria-labelledby="lessons-heading">
          <h2 id="lessons-heading">The lessons behind these cards.</h2>
          {lessons.map(({ link, count }) => (
            <Link key={link!.id} href={link!.href}>
              {link!.title}
              <span>
                {count} {count === 1 ? "card" : "cards"} →
              </span>
            </Link>
          ))}
        </section>
      ) : null}
      {boards.length || traces.length ? (
        <aside className="agent-study-callout">
          <p className="eyebrow">PLAY THE SAME RULES</p>
          <p className="lesson-review-games">
            {boards.map((board) => (
              <Link key={board.id} href={boardURL(board.id)}>
                Connect the Rules: {board.title} →
              </Link>
            ))}
            {traces.map((trace) => (
              <Link key={trace.id} href={traceURL(trace.id)}>
                Trace the Code: {trace.title} →
              </Link>
            ))}
          </p>
        </aside>
      ) : null}
      {deck.references.length ? (
        <section className="references">
          <h2>Go to the source</h2>
          <ul>
            {deck.references.map((url) => (
              <li key={url}>
                <a href={url} rel="noopener noreferrer">
                  {referenceLabel(url)}
                </a>
              </li>
            ))}
          </ul>
        </section>
      ) : null}
      <nav className="lesson-pagination" aria-label="Adjacent topics">
        {prev ? (
          <Link href={deckURL(prev.id)}>
            <small>← Previous topic</small>
            {prev.title}
          </Link>
        ) : (
          <Link href={cardsPath}>
            <small>← All topics</small>
            Go Semantics
          </Link>
        )}
        {next ? (
          <Link href={deckURL(next.id)}>
            <small>Next topic →</small>
            {next.title}
          </Link>
        ) : (
          <Link href={cardsPath}>
            <small>All topics →</small>
            Go Semantics
          </Link>
        )}
      </nav>
    </section>
  );
}
