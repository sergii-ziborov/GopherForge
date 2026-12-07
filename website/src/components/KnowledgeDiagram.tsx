import type { CSSProperties } from "react";
import type { DiagramSpan, KnowledgeDiagram as Diagram } from "@/lib/knowledge-core";

// Structured program state from the shared knowledge document, drawn as HTML.
// The drawing is one image to assistive technology, named by `summary`; the
// same summary is available as visible text under every diagram.

function SpanBar({ span, cells }: { span: DiagramSpan; cells: number }) {
  const length = Math.max(0, span.to - span.from);
  const capEnd = span.cap === undefined ? span.to : span.from + span.cap;
  const spare = Math.max(0, Math.min(capEnd, cells) - span.to);
  const beyond = capEnd > cells;
  const start = Math.max(0, Math.min(span.from, cells - 1));
  const end = Math.max(start + 1, Math.min(Math.max(capEnd, span.to), cells));
  return (
    <div className="kd-span" style={{ gridColumn: `${start + 1} / ${end + 1}` }}>
      <div className="kd-span-bar">
        {length > 0 ? <span className="kd-span-len" style={{ flexGrow: length }} /> : null}
        {spare > 0 || length === 0 ? (
          <span className="kd-span-cap" style={{ flexGrow: Math.max(spare, 1) }} />
        ) : null}
      </div>
      <span className="kd-span-label">
        <strong>{span.label}</strong>
        {span.cap !== undefined ? (
          <>
            {" "}
            len {length} · cap {span.cap}
            {beyond ? " (continues past the cells shown)" : ""}
          </>
        ) : null}
      </span>
    </div>
  );
}

function Visual({ diagram }: { diagram: Diagram }) {
  switch (diagram.kind) {
    case "cells": {
      const cells = diagram.cells ?? [];
      const style = {
        gridTemplateColumns: `repeat(${Math.max(1, cells.length)}, minmax(3.4rem, max-content))`,
      } as CSSProperties;
      return (
        <div className="kd-cells" style={style}>
          {cells.map((cell, index) => (
            <div className={cell.highlight ? "kd-cell is-highlight" : "kd-cell"} key={index}>
              <span className="kd-value">{cell.value}</span>
              {cell.was !== undefined ? (
                <small className="kd-was">
                  was <s>{cell.was}</s>
                </small>
              ) : null}
              <small className="kd-index">{cell.label ?? index}</small>
            </div>
          ))}
          {(diagram.spans ?? []).map((span, index) => (
            <SpanBar span={span} cells={cells.length} key={index} />
          ))}
        </div>
      );
    }
    case "table":
      return (
        <table className="kd-table">
          <thead>
            <tr>
              {(diagram.columns ?? []).map((column, index) => (
                <th key={index}>{column}</th>
              ))}
            </tr>
          </thead>
          <tbody>
            {(diagram.rows ?? []).map((row, index) => (
              <tr className={row.highlight ? "is-highlight" : undefined} key={index}>
                <th>{row.label}</th>
                {row.values.map((value, i) => (
                  <td key={i}>{value}</td>
                ))}
              </tr>
            ))}
          </tbody>
        </table>
      );
    case "stack":
      return (
        <ol className="kd-stack">
          {(diagram.items ?? []).map((item, index) => (
            <li className={item.highlight ? "is-highlight" : undefined} key={index}>
              <code>{item.text}</code>
              {index === 0 ? <span className="kd-tag">top</span> : null}
              {item.note ? <small>{item.note}</small> : null}
            </li>
          ))}
        </ol>
      );
    case "sequence":
      return (
        <ol className="kd-sequence">
          {(diagram.items ?? []).map((item, index) => (
            <li
              className={item.highlight ? "is-highlight" : undefined}
              style={{ marginLeft: `${Math.min(item.level ?? 0, 4) * 1.4}rem` }}
              key={index}
            >
              <code>{item.text}</code>
              {item.note ? <small>{item.note}</small> : null}
            </li>
          ))}
        </ol>
      );
    case "queue": {
      const items = diagram.items ?? [];
      const capacity = diagram.capacity ?? items.length;
      const free = Math.max(0, capacity - items.length);
      return (
        <div className="kd-queue">
          <p className="kd-queue-head">
            <span>{capacity === 0 ? "unbuffered" : `buffer · cap ${capacity}`}</span>
            <span className={diagram.closed ? "kd-tag is-closed" : "kd-tag"}>
              {diagram.closed ? "closed" : "open"}
            </span>
          </p>
          <div className="kd-queue-slots">
            {items.map((item, index) => (
              <div className={item.highlight ? "kd-cell is-highlight" : "kd-cell"} key={index}>
                <span className="kd-value">{item.text}</span>
                <small className="kd-index">{index === 0 ? "next out" : item.note ?? index}</small>
              </div>
            ))}
            {Array.from({ length: free }, (_, index) => (
              <div className="kd-cell is-empty" key={`free-${index}`}>
                <span className="kd-value">·</span>
                <small className="kd-index">free</small>
              </div>
            ))}
            {capacity === 0 && items.length === 0 ? (
              <span className="kd-empty">no buffered values</span>
            ) : null}
          </div>
        </div>
      );
    }
    default:
      return <p className="kd-fallback">{diagram.summary}</p>;
  }
}

export function KnowledgeDiagram({ diagram }: { diagram: Diagram }) {
  return (
    <figure className={`kd kd-${diagram.kind}`}>
      <div className="kd-visual" role="img" aria-label={diagram.summary}>
        <Visual diagram={diagram} />
      </div>
      <figcaption>
        {diagram.caption ? <span className="kd-caption">{diagram.caption}</span> : null}
        <details className="kd-text">
          <summary>Diagram as text</summary>
          <p>{diagram.summary}</p>
        </details>
      </figcaption>
    </figure>
  );
}
