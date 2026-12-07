import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import { pageMetadata } from "@/lib/page-metadata";
import { Code } from "@/components/Code";
import { TracePlayer } from "@/components/TracePlayer";
import { TraceStepsText, traceCodeTokens } from "@/components/PracticeStatic";
import {
  cardByID,
  cardNumber,
  cardURL,
  knowledge,
  lessonLink,
  traceSlug,
  traceURL,
  tracesPath,
} from "@/lib/knowledge";

export const dynamicParams = false;
export function generateStaticParams() {
  return knowledge.traces.map((trace) => ({ id: traceSlug(trace.id) }));
}

const traceBySlug = new Map(knowledge.traces.map((t) => [traceSlug(t.id), t]));

export async function generateMetadata({
  params,
}: {
  params: Promise<{ id: string }>;
}): Promise<Metadata> {
  const { id } = await params;
  const trace = traceBySlug.get(id);
  if (!trace) return { title: "Trace not found" };
  return pageMetadata(
    traceURL(trace.id),
    `${trace.title}: trace the Go code step by step`,
    trace.summary,
  );
}

export default async function Trace({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  const trace = traceBySlug.get(id);
  if (!trace) notFound();
  const lesson = lessonLink(trace.primaryLessonId);
  const related = (trace.relatedLessonIds ?? []).map(lessonLink).filter((l) => l !== null);
  const cards = trace.cardIds.map((c) => cardByID.get(c)).filter((c) => c !== undefined);
  const index = knowledge.traces.findIndex((t) => t.id === trace.id);
  const prev = knowledge.traces[index - 1];
  const next = knowledge.traces[index + 1];
  const tokens = await traceCodeTokens(trace);
  return (
    <section className="page practice-page practice-trace">
      <nav className="back-row" aria-label="Breadcrumb">
        <Link href={tracesPath} className="back">
          ← Trace the Code
        </Link>
      </nav>
      <header className="page-intro">
        <p className="eyebrow">
          TRACE {trace.id} · <span>STEP-BY-STEP MODEL</span>
        </p>
        <h1>{trace.title}</h1>
        <p>{trace.summary}</p>
        <p className="availability">
          A step-by-step model written for this scenario, not a live debugger: each state shown is
          authored, and the complete program was run with{" "}
          {knowledge.toolchain.replace(/^go/, "Go ")} to confirm the result. Step forward and
          back; answer each checkpoint to continue.
        </p>
      </header>
      <TracePlayer trace={trace} code={tokens}>
        <TraceStepsText trace={trace} />
      </TracePlayer>
      <dl className="knowledge-links trace-links">
        {lesson ? (
          <div>
            <dt>Read the lesson</dt>
            <dd>
              <Link href={lesson.href}>{lesson.title}</Link>
            </dd>
          </div>
        ) : null}
        {related.length ? (
          <div>
            <dt>Related lessons</dt>
            <dd>
              {related.map((r, i) => (
                <span key={r.id}>
                  {i ? " · " : ""}
                  <Link href={r.href}>{r.title}</Link>
                </span>
              ))}
            </dd>
          </div>
        ) : null}
        {cards.length ? (
          <div>
            <dt>Cards on this rule</dt>
            <dd>
              {cards.map((card, i) => (
                <span key={card.id}>
                  {i ? " · " : ""}
                  <Link href={cardURL(card)}>
                    #{cardNumber(card.id)} {card.title}
                  </Link>
                </span>
              ))}
            </dd>
          </div>
        ) : null}
      </dl>
      {trace.program ? (
        <details className="knowledge-program">
          <summary>The complete program behind this trace</summary>
          <Code code={trace.program.replace(/\n$/, "")} />
        </details>
      ) : null}
      <nav className="lesson-pagination" aria-label="Adjacent traces">
        {prev ? (
          <Link href={traceURL(prev.id)}>
            <small>← {prev.id}</small>
            {prev.title}
          </Link>
        ) : (
          <Link href={tracesPath}>
            <small>← All traces</small>
            Trace the Code
          </Link>
        )}
        {next ? (
          <Link href={traceURL(next.id)}>
            <small>{next.id} →</small>
            {next.title}
          </Link>
        ) : (
          <Link href={tracesPath}>
            <small>All traces →</small>
            Trace the Code
          </Link>
        )}
      </nav>
    </section>
  );
}
