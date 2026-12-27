// A sample drawn small and still: how each block looks when it is filled, without the code that draws real pages.
import type { ReactNode } from "react";
import { Frame } from "./Frame.tsx";
import type { Definition } from "./fields.ts";
import { chartShape, inline, nodesOf, textLines } from "./sketchText.ts";
import { blockOf, fileName, fill, isRow, type Part, type Row } from "./sketch.ts";

const str = (v: unknown) =>
  typeof v === "number" ? v.toLocaleString("en-US") : typeof v === "string" || typeof v === "boolean" ? String(v) : "";
const rowsOf = (v: unknown): Row[] => (Array.isArray(v) ? v.filter(isRow) : []);
const list = (v: unknown): string[] => (Array.isArray(v) ? v.map(str).filter(Boolean) : []);

/** Words with their bold, code and links, never the signs for them. */
const Words = ({ text }: { text: string }) =>
  inline(text).map(({ kind, text }, i) =>
    kind === "b" ? <b key={i}>{text}</b> : kind === "code" ? <code key={i}>{text}</code> : <span key={i}>{text}</span>,
  );

const Lines = ({ text, most }: { text: string; most: number }) =>
  textLines(text)
    .slice(0, most)
    .map(({ kind, text }, i) => (
      <p key={i} className={kind && `sk-${kind}`}>
        <Words text={text} />
      </p>
    ));

const PICTURE = "M4 19l5-7 4 5 3-3 4 5M16 8h.01";
function Picture({ of = PICTURE, caption }: { of?: string; caption?: string }) {
  return (
    <figure>
      <div className="sk-pic">
        <svg viewBox="0 0 24 24" aria-hidden="true">
          <path d={of} />
        </svg>
      </div>
      {caption && <figcaption>{caption}</figcaption>}
    </figure>
  );
}

function Metric({ row }: { row: Row }) {
  const { value, before, good } = row;
  const number = (v: unknown) => parseFloat(str(v).replace(/,/g, ""));
  const [now, was] = [number(value), number(before)];
  const by = was ? Math.round(((now - was) / Math.abs(was)) * 100) : NaN;
  const change = Number.isFinite(by) && by ? `${by > 0 ? "+" : "−"}${Math.abs(by)}%` : "";
  const tone = change && (good === "up" || good === "down") ? (by > 0 === (good === "up") ? "sk-good" : "sk-bad") : "";
  return (
    <div className="sk-box">
      <small>{str(row.label)}</small>
      <strong>
        {str(value)}
        {row.unit ? <small> {str(row.unit)}</small> : null}
      </strong>
      {change && <em className={tone}>{change}</em>}
    </div>
  );
}

function Chart({ spec }: { spec: Row }) {
  const { line, points } = chartShape(spec);
  const step = 200 / points.length;
  return (
    <svg className="sk-chart" viewBox="0 0 200 72" preserveAspectRatio="none" aria-hidden="true">
      {line ? (
        <polyline points={points.map((y, i) => `${step * (i + 0.5)},${70 - y * 64}`).join(" ")} />
      ) : (
        points.map((y, i) => <rect key={i} x={step * (i + 0.15)} width={step * 0.7} y={72 - y * 66} height={y * 66} />)
      )}
    </svg>
  );
}

/** A block of somebody's own, where only its values are known: the first words as its title, the rest under them. */
function Own({ row, most }: { row: Row; most: number }) {
  const all = Object.values(row).filter((v) => (typeof v === "object" ? v !== null : str(v)));
  const first = all.find((v) => typeof v === "string");
  // The title, then its lists and pictures, then what is said about them.
  const rank = (v: unknown) => (v === first ? 0 : typeof v === "object" ? 1 : 2);
  const values = all.sort((a, b) => rank(a) - rank(b));
  return values.slice(0, most).map((value, i) => (
    <div key={i} className={i === 0 && value === first ? "sk-h" : undefined}>
      {isRow(value) || Array.isArray(value) ? <Draw part={{ value }} most={most} /> : <Words text={str(value)} />}
    </div>
  ));
}

/** Rows of a list nobody knows the shape of: numbers with their names as cards, anything else as lines of a table. */
function Rows({ rows }: { rows: Row[] }) {
  const cells = rows.map((r) => Object.values(r).map(str).filter(Boolean).slice(0, 4));
  const isNumber = (text: string) => /^\D{0,3}\d[\d\s.,]*\D{0,4}$/.test(text);
  if (!cells.every((c) => c.length < 4 && c.some(isNumber) && c.some((t) => !isNumber(t)))) return <Table rows={cells} />;
  return (
    <div className="sk-cols">
      {cells.map((c, i) => {
        const [value, change] = c.filter(isNumber);
        return (
          <div key={i} className="sk-box">
            <small>{c.find((t) => !isNumber(t))}</small>
            <strong>{value}</strong>
            {change && <em>{change}</em>}
          </div>
        );
      })}
    </div>
  );
}

function Table({ columns, rows }: { columns?: unknown[]; rows: unknown[][] }) {
  return (
    <table>
      {columns && (
        <thead>
          <tr>
            {columns.map((c, i) => (
              <th key={i}>{str(c)}</th>
            ))}
          </tr>
        </thead>
      )}
      <tbody>
        {rows.map((row, i) => (
          <tr key={i}>
            {row.map((cell, j) => (
              <td key={j}>
                <Words text={str(cell)} />
              </td>
            ))}
          </tr>
        ))}
      </tbody>
    </table>
  );
}

function Draw({ part, most }: { part: Part; most: number }): ReactNode {
  const { value } = part;
  const row = isRow(value) ? value : {};
  const rows = rowsOf(value).slice(0, most);
  switch (blockOf(part)) {
    case "text":
      return <Lines text={str(value)} most={most} />;
    case "callout":
      return (
        <div className={`sk-callout sk-${str(row.tone)}`}>
          <Lines text={str(row.text)} most={most} />
        </div>
      );
    case "list":
      return list(value)
        .slice(0, most)
        .map((text, i) => (
          <p key={i} className="sk-li">
            <Words text={text} />
          </p>
        ));
    case "checklist":
      return rows.map((r, i) => (
        <p key={i} className={r.done ? "sk-done" : "sk-todo"}>
          <Words text={str(r.text)} />
        </p>
      ));
    case "image":
      return <Picture caption={str(row.alt)} />;
    case "video":
      return <Picture of="M9 7l8 5-8 5z" />;
    case "webpage":
      return (
        <div className="sk-page" aria-hidden="true">
          <i />
          <i />
          <i />
        </div>
      );
    case "file":
      return <div className="sk-box sk-file">{fileName(value) || "File"}</div>;
    case "gallery":
      return (
        <div className="sk-cols">
          {rows.map((r, i) => (
            <Picture key={i} caption={str(r.caption)} />
          ))}
        </div>
      );
    case "compare":
      return (
        <div className="sk-cols">
          <Picture caption="Before" />
          <Picture caption="After" />
        </div>
      );
    case "chart":
      return <Chart spec={row} />;
    case "table":
      return (
        <Table
          columns={Array.isArray(row.columns) ? row.columns : []}
          rows={Array.isArray(row.rows) ? row.rows.filter(Array.isArray).slice(0, most) : []}
        />
      );
    case "metrics":
      return (
        <div className="sk-cols">
          {rows.map((r, i) => (
            <Metric key={i} row={r} />
          ))}
        </div>
      );
    case "code":
      return (
        <div className="sk-code">
          {str(row.code)
            .split("\n")
            .slice(0, most * 2)
            .join("\n")}
        </div>
      );
    case "diff":
      return (
        <div className="sk-code">
          {str(row.diff)
            .split("\n")
            .filter((l) => l && !/^(---|\+\+\+|@@|diff |index )/.test(l))
            .slice(0, most * 2)
            .map((l, i) => (
              <div key={i} className={l.startsWith("+") ? "sk-good" : l.startsWith("-") ? "sk-bad" : undefined}>
                {l}
              </div>
            ))}
        </div>
      );
    case "diagram":
      return (
        <div className="sk-flow">
          {nodesOf(str(row.mermaid)).map((name) => (
            <span key={name} className="sk-box">
              {name}
            </span>
          ))}
        </div>
      );
    case "links":
      return rows.map((r, i) => (
        <p key={i} className="sk-link">
          {str(r.title) || str(r.url)}
        </p>
      ));
    case "choices":
      return (
        <div className="sk-cols">
          {rows.map((r, i) => (
            <div key={i} className="sk-box">
              <b>{str(r.title)}</b>
              <Lines text={str(r.text)} most={2} />
              {list(r.pros).map((t) => (
                <p key={t} className="sk-pro">
                  {t}
                </p>
              ))}
              {list(r.cons).map((t) => (
                <p key={t} className="sk-con">
                  {t}
                </p>
              ))}
            </div>
          ))}
        </div>
      );
    case "rows":
      return <Rows rows={rows} />;
    default:
      return <Own row={row} most={most} />;
  }
}

/** blocks: the custom blocks a template uses, where they are known; each is drawn from its own HTML. */
export function Sketch({ parts, small, blocks }: { parts: Part[]; small?: boolean; blocks?: Record<string, Definition> }) {
  return (
    <div className="sk">
      {parts.slice(0, small ? 5 : 30).map((part, i) => {
        const own = part.block ? blocks?.[part.block] : undefined;
        return (
          <section key={i}>
            {part.label && <h4>{part.label}</h4>}
            {own?.html && isRow(part.value) ? (
              <Frame title={part.label || part.block || ""} html={`<style>${own.css ?? ""}</style>${fill(own.html, part.value)}`} />
            ) : (
              <Draw part={part} most={small ? 4 : 12} />
            )}
          </section>
        );
      })}
    </div>
  );
}
