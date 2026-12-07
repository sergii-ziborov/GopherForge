import Link from "next/link";
import { codeToTokens } from "shiki";
import { Code } from "./Code";
import { InlineCode, plainText } from "./InlineCode";
import { KnowledgeDiagram } from "./KnowledgeDiagram";
import type { TokenLines } from "./TracePlayer";
import {
  boardURL,
  cardByID,
  cardNumber,
  cardURL,
  knowledge,
  lessonLink,
  reviewForLesson,
  traceURL,
  type RuleBoard,
  type TraceScenario,
} from "@/lib/knowledge";

// Server-rendered practice content: the no-JavaScript form of each game and
// the lesson page's review block. Everything here is plain HTML.

/** A board's answer key: every pair with its reason, card and lesson. */
export function BoardKey({ board }: { board: RuleBoard }) {
  return (
    <ol className="rule-key-list">
      {board.pairs.map((pair) => {
        const card = cardByID.get(pair.cardId);
        const lesson = card ? lessonLink(card.primaryLessonId) : null;
        return (
          <li key={pair.id}>
            <p className="rule-key-pair">
              <span>
                {pair.leftIsCode ? <code>{plainText(pair.left)}</code> : <InlineCode text={pair.left} />}
              </span>
              <span aria-hidden="true"> → </span>
              <span className="visually-hidden"> leads to </span>
              <strong>
                <InlineCode text={pair.right} />
              </strong>
            </p>
            <p>
              <InlineCode text={pair.why} />
            </p>
            {card ? (
              <p className="small-note">
                Card <Link href={cardURL(card)}>#{cardNumber(card.id)} {card.title}</Link>
                {lesson ? (
                  <>
                    {" "}
                    · Lesson <Link href={lesson.href}>{lesson.title}</Link>
                  </>
                ) : null}
              </p>
            ) : null}
          </li>
        );
      })}
    </ol>
  );
}

/** Every input, step, state and checkpoint of a trace, with the answers. */
export async function TraceStepsText({ trace }: { trace: TraceScenario }) {
  return (
    <div className="trace-text">
      {trace.inputs.map((input) => {
        const code = input.code ?? trace.code;
        return (
          <section key={input.id} className="trace-text-input">
            <h3>Input: {input.label}</h3>
            <Code code={code.join("\n")} actions={false} />
            <ol className="trace-text-steps">
              {input.steps.map((step, index) => (
                <li key={index}>
                  <p className="card-meta">
                    STEP {index + 1} · LINE {step.line}
                  </p>
                  <p>
                    <code>{code[step.line - 1]?.trim()}</code>
                  </p>
                  <p>
                    <InlineCode text={step.note} />
                  </p>
                  {step.state.map((diagram, i) => (
                    <KnowledgeDiagram diagram={diagram} key={i} />
                  ))}
                  {input.checkpoints
                    .filter((c) => c.afterStep === index)
                    .map((c) => (
                      <div className="trace-text-checkpoint" key={c.id}>
                        <p>
                          <strong>
                            Checkpoint: <InlineCode text={c.prompt} />
                          </strong>
                        </p>
                        {c.kind === "choice" ? (
                          <ul>
                            {(c.options ?? []).map((o) =>
                              c.correct?.includes(o.id) ? (
                                <li key={o.id}>
                                  <strong>Correct:</strong> <InlineCode text={o.text} />
                                </li>
                              ) : (
                                <li key={o.id}>
                                  <strong>Not this:</strong> <InlineCode text={o.text} />
                                  {o.whyNot ? (
                                    <>
                                      {" "}
                                      (<InlineCode text={o.whyNot} />)
                                    </>
                                  ) : null}
                                </li>
                              ),
                            )}
                          </ul>
                        ) : (
                          <>
                            <p>
                              Events:{" "}
                              {(c.tokens ?? []).map((t, i) => (
                                <span key={t.id}>
                                  {i ? " · " : ""}
                                  <InlineCode text={t.text} />
                                </span>
                              ))}
                            </p>
                            <p>Any order is correct if it keeps every rule:</p>
                            <ul>
                              {(c.constraints ?? []).map((rule) => {
                                const text = (id: string) =>
                                  c.tokens?.find((t) => t.id === id)?.text ?? id;
                                return (
                                  <li key={`${rule.before}-${rule.after}`}>
                                    <InlineCode text={text(rule.before)} /> before{" "}
                                    <InlineCode text={text(rule.after)} />:{" "}
                                    <InlineCode text={rule.reason} />
                                  </li>
                                );
                              })}
                            </ul>
                          </>
                        )}
                        <p>
                          <InlineCode text={c.explanation} />
                        </p>
                      </div>
                    ))}
                </li>
              ))}
            </ol>
          </section>
        );
      })}
    </div>
  );
}

/** Highlighted tokens for the player's line-by-line code view. */
export async function traceCodeTokens(trace: TraceScenario) {
  const out: Record<string, TokenLines> = {};
  for (const input of trace.inputs) {
    const { tokens } = await codeToTokens((input.code ?? trace.code).join("\n"), {
      lang: "go",
      theme: "github-dark",
    });
    out[input.id] = tokens.map((line) => line.map((t) => [t.content, t.color ?? "#e1e4e8"]));
  }
  return out;
}

/** "Review this lesson": the cards, boards and traces built on it. */
export function LessonReview({ lessonID }: { lessonID: string }) {
  const { cards, boards, traces } = reviewForLesson(knowledge, lessonID);
  if (!cards.length && !boards.length && !traces.length) return null;
  return (
    <section className="lesson-review" id="review" aria-labelledby="review-heading">
      <p className="eyebrow">PRACTICE & REVIEW</p>
      <h2 id="review-heading">Review this lesson.</h2>
      <p>
        Short questions on the rules this lesson teaches, each with its answer, the reason and a
        checked program. Free, no account; practice results stay in this browser.
      </p>
      {cards.length ? (
        <ul className="lesson-review-cards">
          {cards.map((card) => (
            <li key={card.id}>
              <Link href={cardURL(card)}>
                <small>#{cardNumber(card.id)}</small> {card.title}
              </Link>
            </li>
          ))}
        </ul>
      ) : null}
      {boards.length || traces.length ? (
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
      ) : null}
    </section>
  );
}
