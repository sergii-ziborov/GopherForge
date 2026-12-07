import Link from "next/link";
import { Code } from "./Code";
import { InlineCode } from "./InlineCode";
import { KnowledgeDiagram } from "./KnowledgeDiagram";
import {
  cardAnchor,
  cardByID,
  cardLinks,
  cardNumber,
  cardURL,
  difficultyLabel,
  kindLabel,
  knowledge,
  verificationNote,
  type KnowledgeCard,
} from "@/lib/knowledge";

const programLabel: Record<string, string> = {
  run: "Complete program and its output",
  "compile-error": "Complete program (fails to compile)",
  panic: "Complete program (panics at run time)",
  race: "Complete program (run with go run -race)",
};

export const referenceLabel = (url: string) => {
  try {
    const u = new URL(url);
    return u.hostname.replace(/^www\./, "") + u.pathname + u.hash;
  } catch {
    return url;
  }
};

/**
 * One card, entirely in the HTML: question and code up front, the answer,
 * reason, fix, diagram, lesson links, references and how it was verified
 * behind a native disclosure that works without JavaScript.
 */
export async function KnowledgeCardView({
  card,
  heading = "h2",
}: {
  card: KnowledgeCard;
  heading?: "h2" | "h3";
}) {
  const anchor = cardAnchor(card.id);
  const number = cardNumber(card.id);
  const { lesson, related } = cardLinks(card);
  const compare = card.compare
    .map((id) => cardByID.get(id))
    .filter((c) => c !== undefined);
  const Heading = heading;
  return (
    <article className="knowledge-card" id={anchor} aria-labelledby={`${anchor}-title`}>
      <header>
        <p className="card-meta">
          <a href={`#${anchor}`} className="knowledge-number">
            #{number}
          </a>
          <span>
            {kindLabel(card.kind)} · {difficultyLabel(card.difficulty)}
          </span>
        </p>
        <Heading id={`${anchor}-title`}>{card.title}</Heading>
      </header>
      <p className="knowledge-prompt">
        <InlineCode text={card.front.prompt} />
      </p>
      {card.front.code ? <Code code={card.front.code} actions={false} /> : null}
      <details className="card-answer">
        <summary>
          <span className="when-closed">Show answer</span>
          <span className="when-open">Hide answer</span>
        </summary>
        <div className="card-answer-body">
          <p className="knowledge-answer">
            <span className="visually-hidden">Answer: </span>
            <InlineCode text={card.back.answer} />
          </p>
          <p className="knowledge-why">
            <InlineCode text={card.back.why} />
          </p>
          {card.back.fix ? (
            <div className="walkthrough">
              <strong>Fix</strong>
              <p>
                <InlineCode text={card.back.fix} />
              </p>
            </div>
          ) : null}
          {card.back.diagram ? <KnowledgeDiagram diagram={card.back.diagram} /> : null}
          {card.versionNote ? <p className="knowledge-version">{card.versionNote}</p> : null}
          <dl className="knowledge-links">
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
                  {related.map((r, index) => (
                    <span key={r.id}>
                      {index ? " · " : ""}
                      <Link href={r.href}>{r.title}</Link>
                    </span>
                  ))}
                </dd>
              </div>
            ) : null}
            {compare.length ? (
              <div>
                <dt>Compare with</dt>
                <dd>
                  {compare.map((c, index) => (
                    <span key={c.id}>
                      {index ? " · " : ""}
                      <Link href={cardURL(c)}>
                        #{cardNumber(c.id)} {c.title}
                      </Link>
                    </span>
                  ))}
                </dd>
              </div>
            ) : null}
            {card.references.length ? (
              <div>
                <dt>Official references</dt>
                <dd>
                  {card.references.map((url, index) => (
                    <span key={url}>
                      {index ? " · " : ""}
                      <a href={url} rel="noopener noreferrer">
                        {referenceLabel(url)}
                      </a>
                    </span>
                  ))}
                </dd>
              </div>
            ) : null}
          </dl>
          {card.program ? (
            <details className="knowledge-program">
              <summary>{programLabel[card.executionMode] ?? "Complete program"}</summary>
              <Code code={card.program.replace(/\n$/, "")} />
              {card.acceptedOutputs?.length ? (
                <>
                  <p className="small-note">Any of these outputs is correct:</p>
                  {card.acceptedOutputs.map((output) => (
                    <pre className="knowledge-output" key={output}>
                      {output}
                    </pre>
                  ))}
                </>
              ) : card.expectedOutput !== undefined ? (
                <>
                  <p className="small-note">Expected output:</p>
                  <pre className="knowledge-output">{card.expectedOutput}</pre>
                </>
              ) : null}
            </details>
          ) : null}
          <p className="knowledge-verified">
            {verificationNote(card, knowledge.toolchain)}
            {card.app === "native-only" && card.nativeOnlyReason
              ? ` Native Go only: ${card.nativeOnlyReason}`
              : ""}
          </p>
        </div>
      </details>
    </article>
  );
}
