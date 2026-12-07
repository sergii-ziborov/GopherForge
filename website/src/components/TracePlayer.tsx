"use client";
import { useEffect, useState, type ReactNode } from "react";
import {
  judgeChoice,
  judgeOrder,
  startingOrder,
  type TraceCheckpoint,
  type TraceScenario,
} from "@/lib/knowledge-core";
import { readPractice, updatePractice, type TraceMark } from "@/lib/practice-progress";
import { KnowledgeDiagram } from "./KnowledgeDiagram";
import { InlineCode, plainText } from "./InlineCode";

/** Highlighted code: per line, [text, color] tokens from the server. */
export type TokenLines = [string, string][][];
type Answer = {
  solved: boolean;
  wrong: number;
  reason?: string;
  revealed?: boolean;
  choice?: string;
};

const key = (input: string, checkpoint: string) => `${input}/${checkpoint}`;

/**
 * Trace the Code: an authored step-by-step model, not a debugger. Step
 * forward and back, see the state, answer checkpoints. Choice checkpoints
 * accept every listed correct option; order checkpoints accept any order
 * that keeps the constraints. Without JavaScript the children (every step
 * and checkpoint as text) are the page.
 */
export function TracePlayer({
  trace,
  code,
  children,
}: {
  trace: TraceScenario;
  code: Record<string, TokenLines>;
  children: ReactNode;
}) {
  const [mounted, setMounted] = useState(false);
  const [inputIndex, setInputIndex] = useState(0);
  const [step, setStep] = useState(0);
  const [answers, setAnswers] = useState<Record<string, Answer>>({});
  const [drafts, setDrafts] = useState<Record<string, string[]>>({});
  const [previous, setPrevious] = useState<TraceMark | null>(null);

  useEffect(() => {
    const initial: Record<string, string[]> = {};
    for (const input of trace.inputs)
      for (const checkpoint of input.checkpoints)
        if (checkpoint.kind === "order")
          initial[key(input.id, checkpoint.id)] = startingOrder(checkpoint);
    setDrafts(initial);
    setPrevious(readPractice().traces[trace.id] ?? null);
    setMounted(true);
  }, [trace]);

  const input = trace.inputs[inputIndex];
  const lines = code[input?.id] ?? [];
  const current = input?.steps[step];
  const here = input?.checkpoints.filter((c) => c.afterStep === step) ?? [];
  const pending = here.find((c) => !answers[key(input.id, c.id)]?.solved);
  const last = input ? step === input.steps.length - 1 : true;
  const complete =
    !!input && last && input.checkpoints.every((c) => answers[key(input.id, c.id)]?.solved);
  const firstTry = input
    ? input.checkpoints.filter((c) => {
        const a = answers[key(input.id, c.id)];
        return a?.solved && !a.wrong && !a.revealed;
      }).length
    : 0;

  useEffect(() => {
    if (!complete || !input) return;
    updatePractice((p) => {
      p.traces[trace.id] = {
        at: new Date().toISOString(),
        input: input.id,
        firstTry,
        total: input.checkpoints.length,
      };
    });
    // Saved once each time an input is completed.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [complete, input?.id]);

  if (!mounted || !input || !current) return <>{children}</>;

  const answer = (c: TraceCheckpoint) => answers[key(input.id, c.id)] ?? { solved: false, wrong: 0 };
  const record = (c: TraceCheckpoint, next: Answer) =>
    setAnswers((a) => ({ ...a, [key(input.id, c.id)]: next }));

  function choose(c: TraceCheckpoint, optionID: string) {
    const a = answer(c);
    if (a.solved) return;
    const verdict = judgeChoice(optionID, c);
    record(
      c,
      verdict.correct
        ? { ...a, solved: true, reason: undefined, choice: optionID }
        : { ...a, wrong: a.wrong + 1, reason: verdict.reason, choice: optionID },
    );
  }

  function checkOrder(c: TraceCheckpoint) {
    const a = answer(c);
    if (a.solved) return;
    const verdict = judgeOrder(drafts[key(input.id, c.id)] ?? [], c);
    record(
      c,
      verdict.correct
        ? { ...a, solved: true, reason: undefined }
        : { ...a, wrong: a.wrong + 1, reason: verdict.reason },
    );
  }

  function move(c: TraceCheckpoint, index: number, by: number) {
    const k = key(input.id, c.id);
    const order = [...(drafts[k] ?? [])];
    const to = index + by;
    if (to < 0 || to >= order.length) return;
    [order[index], order[to]] = [order[to], order[index]];
    setDrafts((d) => ({ ...d, [k]: order }));
    if (answer(c).reason) record(c, { ...answer(c), reason: undefined });
  }

  function selectInput(index: number) {
    setInputIndex(index);
    setStep(0);
  }

  function restart() {
    setAnswers((a) =>
      Object.fromEntries(Object.entries(a).filter(([k]) => !k.startsWith(`${input.id}/`))),
    );
    setDrafts((d) => {
      const next = { ...d };
      for (const c of input.checkpoints)
        if (c.kind === "order") next[key(input.id, c.id)] = startingOrder(c);
      return next;
    });
    setStep(0);
  }

  const checkpoint = (c: TraceCheckpoint) => {
    const a = answer(c);
    const k = key(input.id, c.id);
    const reveal = () => record(c, { ...a, solved: true, revealed: true, reason: undefined });
    const tokenText = (id: string) => c.tokens?.find((t) => t.id === id)?.text ?? id;
    return (
      <fieldset className="trace-checkpoint" key={k}>
        <legend>
          <span className="eyebrow">CHECKPOINT</span>
          <InlineCode text={c.prompt} />
        </legend>
        {c.kind === "choice" ? (
          <div className="answers">
            {(c.options ?? []).map((o) => {
              const right = a.solved && c.correct?.includes(o.id);
              const missed = !a.solved && a.choice === o.id;
              return (
                <button
                  type="button"
                  key={o.id}
                  className={`answer ${right ? "correct" : missed ? "incorrect" : ""}`}
                  aria-disabled={a.solved || undefined}
                  onClick={() => choose(c, o.id)}
                >
                  {right ? <span aria-hidden="true">✓ </span> : null}
                  <InlineCode text={o.text} />
                </button>
              );
            })}
          </div>
        ) : (
          <>
            <ol className="trace-order">
              {(drafts[k] ?? []).map((id, index, all) => (
                <li key={id}>
                  <span className="trace-order-text">
                    <InlineCode text={tokenText(id)} />
                  </span>
                  <span className="trace-order-moves">
                    <button
                      type="button"
                      onClick={() => move(c, index, -1)}
                      disabled={a.solved || index === 0}
                      aria-label={`Move “${plainText(tokenText(id))}” earlier`}
                    >
                      ↑
                    </button>
                    <button
                      type="button"
                      onClick={() => move(c, index, 1)}
                      disabled={a.solved || index === all.length - 1}
                      aria-label={`Move “${plainText(tokenText(id))}” later`}
                    >
                      ↓
                    </button>
                  </span>
                </li>
              ))}
            </ol>
            {!a.solved ? (
              <button type="button" className="button" onClick={() => checkOrder(c)}>
                Check this order
              </button>
            ) : null}
          </>
        )}
        <div role="status">
          {a.reason ? (
            <div className="feedback">
              <strong>Not quite.</strong>
              <p>
                <InlineCode text={a.reason} />
              </p>
            </div>
          ) : null}
          {a.solved ? (
            <div className="feedback good">
              <strong>
                {a.revealed ? "The answer." : a.wrong ? "Correct now." : "Correct on the first try."}
              </strong>
              {c.kind === "choice" && (c.correct?.length ?? 0) > 1 ? (
                <p>
                  More than one answer is right here:{" "}
                  {c.correct!.map((id, i) => (
                    <span key={id}>
                      {i ? " · " : ""}
                      <InlineCode text={c.options?.find((o) => o.id === id)?.text ?? id} />
                    </span>
                  ))}
                </p>
              ) : null}
              {c.kind === "order" && c.constraints?.length ? (
                <>
                  <p>Any order that keeps these rules is correct:</p>
                  <ul>
                    {c.constraints.map((rule) => (
                      <li key={`${rule.before}-${rule.after}`}>
                        <InlineCode text={tokenText(rule.before)} /> before{" "}
                        <InlineCode text={tokenText(rule.after)} />:{" "}
                        <InlineCode text={rule.reason} />
                      </li>
                    ))}
                  </ul>
                </>
              ) : null}
              <p>
                <InlineCode text={c.explanation} />
              </p>
            </div>
          ) : null}
        </div>
        {!a.solved && a.wrong ? (
          <button type="button" className="text-button" onClick={reveal}>
            Show the answer
          </button>
        ) : null}
      </fieldset>
    );
  };

  return (
    <div className="trace-player">
      {trace.inputs.length > 1 ? (
        <div className="trace-inputs" role="group" aria-label="Input">
          {trace.inputs.map((x, index) => (
            <button
              type="button"
              key={x.id}
              className="button secondary"
              aria-pressed={index === inputIndex}
              onClick={() => selectInput(index)}
            >
              {x.label}
            </button>
          ))}
        </div>
      ) : null}
      <div className="trace-stage">
        <ol className="trace-code" aria-label="Code">
          {lines.map((tokens, index) => {
            const active = index + 1 === current.line;
            return (
              <li key={index} className={active ? "is-current" : undefined} aria-current={active ? "step" : undefined}>
                <span className="trace-gutter" aria-hidden="true">
                  {active ? "▶" : index + 1}
                </span>
                <code>
                  {tokens.map(([text, color], i) => (
                    <span key={i} style={{ color }}>
                      {text}
                    </span>
                  ))}
                  {tokens.length ? null : " "}
                </code>
                {active ? <span className="visually-hidden"> (current line {index + 1})</span> : null}
              </li>
            );
          })}
        </ol>
        <div className="trace-state" aria-live="polite">
          <p className="card-meta">
            STEP {step + 1} / {input.steps.length} · LINE {current.line}
          </p>
          <p className="trace-note">
            <InlineCode text={current.note} />
          </p>
          {current.state.map((diagram, index) => (
            <KnowledgeDiagram diagram={diagram} key={index} />
          ))}
        </div>
      </div>
      {here.map(checkpoint)}
      <div className="trace-controls">
        <button
          type="button"
          className="button secondary"
          disabled={step === 0 && !input.checkpoints.some((c) => answers[key(input.id, c.id)])}
          onClick={restart}
        >
          Start over
        </button>
        <button
          type="button"
          className="button secondary"
          disabled={step === 0}
          onClick={() => setStep((s) => s - 1)}
        >
          ← Back
        </button>
        <button
          type="button"
          className="button"
          disabled={last || !!pending}
          onClick={() => setStep((s) => s + 1)}
        >
          Next step →
        </button>
      </div>
      {pending ? <p className="small-note">Answer the checkpoint to continue.</p> : null}
      {complete ? (
        <div className="rule-summary" aria-live="polite">
          <p className="eyebrow">TRACE COMPLETE</p>
          <p>
            <strong>
              First try: {firstTry} of {input.checkpoints.length} checkpoints.
            </strong>{" "}
            Retries and revealed answers count as completed, not as first-try answers.
          </p>
          <p className="rule-summary-actions">
            {trace.inputs.length > 1 ? (
              <button
                type="button"
                className="button"
                onClick={() => selectInput((inputIndex + 1) % trace.inputs.length)}
              >
                Try another input: {trace.inputs[(inputIndex + 1) % trace.inputs.length].label}
              </button>
            ) : null}
            <button type="button" className="button secondary" onClick={restart}>
              Trace this input again
            </button>
          </p>
        </div>
      ) : previous ? (
        <p className="small-note">
          Last time in this browser: {previous.firstTry} of {previous.total} checkpoints on the first try.
        </p>
      ) : null}
      <details className="rule-key">
        <summary>Every step and answer as text</summary>
        {children}
      </details>
    </div>
  );
}
