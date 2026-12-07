import type { Metadata } from "next";
import Link from "next/link";
import { pageMetadata } from "@/lib/page-metadata";
import {
  boardsPath,
  cardByID,
  cardNumber,
  cardURL,
  knowledge,
  lessonLink,
  practicePath,
  tracesPath,
  traceURL,
} from "@/lib/knowledge";

const { traces } = knowledge;

export const metadata: Metadata = {
  ...pageMetadata(
    tracesPath,
    "Trace the Code: step through Go slices, defer, channels and select",
    "Step-by-step models of short Go programs: append and capacity, typed nil, the defer stack, range closures, map lookup, channel close, select and happens-before. Predict each next state.",
  ),
  ...(traces.length ? {} : { robots: { index: false, follow: true } }),
};

export default function TraceTheCode() {
  return (
    <section className="page practice-page">
      <nav className="back-row" aria-label="Breadcrumb">
        <Link href={practicePath} className="back">
          ← Practice & Review
        </Link>
      </nav>
      <header className="page-intro">
        <p className="eyebrow">TRACE THE CODE · STEP-BY-STEP MODELS</p>
        <h1>
          Trace the Code. <em>Follow the state that makes Go surprising.</em>
        </h1>
        <p>
          Each scenario is a short real Go program. Step through it with the current line
          highlighted and the state beside it: slice cells and capacity, an interface&rsquo;s
          dynamic type and value, the defer stack, a channel buffer. At each checkpoint, predict
          what happens next or arrange events in an order that can happen.
        </p>
        <p className="availability">
          These are authored step-by-step models, not a live debugger. The program behind each one
          was run with {knowledge.toolchain.replace(/^go/, "Go ")} to confirm where the model ends.
          Where several outcomes or orders are valid, every valid one is accepted. Results are
          saved only in this browser.
        </p>
      </header>
      {traces.length ? (
        <ol className="practice-topics">
          {traces.map((trace) => {
            const lesson = lessonLink(trace.primaryLessonId);
            const checkpoints = trace.inputs.reduce((n, i) => n + i.checkpoints.length, 0);
            return (
              <li key={trace.id}>
                <span className="direction-number">{trace.id}</span>
                <div>
                  <h2>
                    <Link href={traceURL(trace.id)}>{trace.title}</Link>
                  </h2>
                  <p>{trace.summary}</p>
                  <p className="practice-topic-cards">
                    {trace.inputs.length} inputs · {checkpoints} checkpoints
                    {lesson ? (
                      <>
                        {" "}
                        · Lesson <Link href={lesson.href}>{lesson.title}</Link>
                      </>
                    ) : null}
                    {trace.cardIds.map((id) => {
                      const card = cardByID.get(id);
                      return card ? (
                        <span key={id}>
                          {" "}
                          · <Link href={cardURL(card)}>#{cardNumber(id)}</Link>
                        </span>
                      ) : null;
                    })}
                  </p>
                  <Link className="text-link" href={traceURL(trace.id)}>
                    Trace it →
                  </Link>
                </div>
              </li>
            );
          })}
        </ol>
      ) : (
        <p className="empty">The scenarios are in review and appear here once they are checked.</p>
      )}
      <aside className="agent-study-callout">
        <p className="eyebrow">MORE PRACTICE</p>
        <p>
          <Link href={boardsPath}>Connect the Rules</Link> pairs each rule with its consequence.
          The <Link href="/practice/cards/go">Go Semantics cards</Link> explain every rule with a
          checked program.
        </p>
      </aside>
    </section>
  );
}
