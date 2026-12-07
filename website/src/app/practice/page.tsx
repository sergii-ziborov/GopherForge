import Link from "next/link";
import { appStore } from "@/lib/course";
import { pageMetadata } from "@/lib/page-metadata";
import { releases } from "@/lib/releases";
import { KnowledgeCardView } from "@/components/KnowledgeCard";
import {
  appPracticeSince,
  boardsPath,
  cardByID,
  cardsPath,
  knowledge,
  tracesPath,
} from "@/lib/knowledge";

const { cards, decks, boards, traces } = knowledge;
const pairs = boards.reduce((n, b) => n + b.pairs.length, 0);

export const metadata = pageMetadata(
  "/practice",
  "Go practice & review: cards, matching boards and code traces",
  `Free Go practice: ${cards.length} answer cards on Go semantics in ${decks.length} topics, Connect the Rules matching boards and Trace the Code step-by-step models. No account.`,
);

export default function Practice() {
  const sample = cardByID.get("go.semantics.013") ?? cards[0];
  return (
    <section className="page practice-page">
      <header className="page-intro">
        <p className="eyebrow">PRACTICE & REVIEW</p>
        <h1>
          Remember the rule. <em>Know why it holds.</em>
        </h1>
        <p>
          Short Go practice built from the same reviewed content as the GopherForge app: answer
          cards on the rules that surprise, boards that connect a condition to its consequence,
          and traces that step through what a program does. Every answer explains its reason and
          links the lesson that teaches it.
        </p>
      </header>
      <div className="inline-stats">
        <span>
          <strong>{cards.length}</strong> cards
        </span>
        <span>
          <strong>{decks.length}</strong> topics
        </span>
        <span>
          <strong>{boards.length}</strong> boards
        </span>
        <span>
          <strong>{traces.length}</strong> traces
        </span>
      </div>
      <div className="download-grid practice-modes">
        <section className="download-card">
          <p className="eyebrow">CARDS · GO SEMANTICS</p>
          <h2>
            <Link href={cardsPath}>Cards</Link>
          </h2>
          <p>
            A question and a few lines of Go. Answer in your head, then open the answer: the
            result, the exact reason, a fix and, where state is the point, a diagram.
          </p>
          <p className="small-note">
            {cards.length} cards in {decks.length} topics, from zero values to the memory model.
          </p>
          <Link className="button" href={cardsPath}>
            Browse the topics →
          </Link>
        </section>
        <section className="download-card">
          <p className="eyebrow">MATCHING</p>
          <h2>
            <Link href={boardsPath}>Connect the Rules</Link>
          </h2>
          <p>
            Two columns: conditions and code on the left, consequences on the right. Tap one, then
            its partner. Wrong pairs flash and stay editable; Why? explains each pair.
          </p>
          <p className="small-note">
            {boards.length
              ? `${boards.length} boards, ${pairs} pairs. First-try answers are counted apart from completion.`
              : "Boards are in review and appear here when they are checked."}
          </p>
          <Link className="button" href={boardsPath}>
            {boards.length ? "Play a board →" : "About the boards →"}
          </Link>
        </section>
        <section className="download-card">
          <p className="eyebrow">STEP-BY-STEP MODELS</p>
          <h2>
            <Link href={tracesPath}>Trace the Code</Link>
          </h2>
          <p>
            Step through a short real program with the current line highlighted and its state
            beside it, then predict what happens next or put events in a valid order.
          </p>
          <p className="small-note">
            {traces.length
              ? `${traces.length} scenarios, each with a second input to test the same idea.`
              : "Scenarios are in review and appear here when they are checked."}
          </p>
          <Link className="button" href={tracesPath}>
            {traces.length ? "Trace a program →" : "About the traces →"}
          </Link>
        </section>
      </div>
      {sample ? (
        <section className="practice-sample" aria-labelledby="sample-heading">
          <p className="eyebrow">TRY ONE CARD</p>
          <h2 id="sample-heading">Predict, then open the answer.</h2>
          <KnowledgeCardView card={sample} heading="h3" />
        </section>
      ) : null}
      <section className="practice-where" aria-labelledby="where-heading">
        <h2 id="where-heading">Where your practice is kept.</h2>
        <div className="tradeoffs">
          <div>
            <h3>On this website</h3>
            <p>
              Everything is free and readable without an account. Again and Good ratings, board
              results and trace results are saved only in this browser&rsquo;s local storage. They
              are never sent to a server, and clearing site data removes them.
            </p>
          </div>
          <div>
            <h3>In the GopherForge app</h3>
            <p>
              {appPracticeSince
                ? `From version ${appPracticeSince}, `
                : `Practice & Review is coming to the iPhone and iPad app in an update after ${releases.public.version}. There, `}
              cards unlock as you complete lessons, due reviews are scheduled per card, and the
              history stays offline on your device with the installed course. Web and app progress
              are separate.
            </p>
            <a className="button secondary" href={appStore}>
              GopherForge on the App Store ↗
            </a>
          </div>
        </div>
      </section>
    </section>
  );
}
