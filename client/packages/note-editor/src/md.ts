// The Markdown line scanner the live look draws from. It reports ranges inside the source text and never
// rebuilds text, so an editor that only styles these ranges cannot change what is saved.

type SpanKind = "syntax" | "strong" | "em" | "code" | "strike" | "link";

/** A styled range inside one line, as offsets into that line. */
interface Span {
  from: number;
  to: number;
  kind: SpanKind;
}

type LineKind =
  "title" | "blank" | "text" | "heading" | "task" | "bullet" | "ordered" | "quote" | "fence" | "code" | "table" | "image" | "rule";

export interface LineInfo {
  kind: LineKind;
  /** Heading level, 1 to 6. */
  level?: number;
  spans: Span[];
  /** A checklist item: where its "- [ ] " prefix sits and where the one character to flip is. */
  task?: { from: number; to: number; mark: number; checked: boolean };
  /** A line that is only a picture. */
  image?: { alt: string; src: string };
}

const FENCE = /^\s{0,3}(`{3,}|~{3,})(.*)$/s;
const HEADING = /^(#{1,6})[ \t]+/;
const TASK = /^(\s*)([-*+])[ \t]\[([ xX])\][ \t]/;
const BULLET = /^(\s*)([-*+])[ \t]+/;
const ORDERED = /^(\s*)(\d{1,9}[.)])[ \t]+/;
const QUOTE = /^\s{0,3}>[ \t]?/;
const RULE = /^\s{0,3}(\*{3,}|-{3,}|_{3,})[ \t\r]*$/;
const TABLE = /^\s*\|.*\|[ \t\r]*$/;
const IMAGE = /^!\[([^\]]*)\]\(([^)\s]+)\)[ \t\r]*$/;
// Only closed pairs match, so half-typed or odd syntax stays visible as it was typed.
const INLINE =
  /(`+)([^`]+?)\1|(?<![*_])(\*\*\*|___)(?=[^\s*_])(.+?)(?<=[^\s*_])\3(?![*_])|(\*\*|__)(?=\S)(.+?)(?<=\S)\5|(~~)(?=\S)(.+?)(?<=\S)\7|(?<![\p{L}\p{N}_*])(\*|_)(?=\S)(.+?)(?<=\S)\9(?![\p{L}\p{N}_*])|\[([^\]]+)\]\(([^)\s]+)\)/gu;

/** The fence that is open after this line, or "" when none is. */
export function fenceAfter(text: string, open: string): string {
  const m = FENCE.exec(text);
  if (!m?.[1]) return open;
  const rest = m[2] ?? "";
  // "```a```" on one line is code inside text, and "```js" inside a block doesn't close it.
  if (!open) return m[1].startsWith("`") && rest.includes("`") ? "" : m[1];
  return m[1][0] === open[0] && m[1].length >= open.length && rest.trim() === "" ? "" : open;
}

function inline(text: string, start: number, spans: Span[]): void {
  INLINE.lastIndex = start;
  for (let m = INLINE.exec(text); m; m = INLINE.exec(text)) {
    const at = m.index;
    const end = at + m[0].length;
    const pair = (mark: string, ...kinds: SpanKind[]) => {
      spans.push({ from: at, to: at + mark.length, kind: "syntax" });
      for (const kind of kinds) spans.push({ from: at + mark.length, to: end - mark.length, kind });
      spans.push({ from: end - mark.length, to: end, kind: "syntax" });
    };
    if (m[1]) pair(m[1], "code");
    else if (m[3]) pair(m[3], "strong", "em");
    else if (m[5]) pair(m[5], "strong");
    else if (m[7]) pair(m[7], "strike");
    else if (m[9]) pair(m[9], "em");
    else if (m[11]) {
      const textEnd = at + 1 + m[11].length;
      spans.push({ from: at, to: at + 1, kind: "syntax" });
      spans.push({ from: at + 1, to: textEnd, kind: "link" });
      spans.push({ from: textEnd, to: end, kind: "syntax" });
    }
  }
}

/** What one line is, given the fence that was open before it. */
export function scanLine(text: string, open: string): LineInfo {
  if (fenceAfter(text, open) !== open) return { kind: "fence", spans: [] };
  if (open) return { kind: "code", spans: [] };
  if (text.trim() === "") return { kind: "blank", spans: [] };
  const spans: Span[] = [];
  const image = IMAGE.exec(text);
  if (image) return { kind: "image", spans, image: { alt: image[1] ?? "", src: image[2] ?? "" } };
  if (RULE.test(text)) return { kind: "rule", spans };
  if (TABLE.test(text)) return { kind: "table", spans };
  const heading = HEADING.exec(text);
  if (heading?.[1]) {
    spans.push({ from: 0, to: heading[0].length, kind: "syntax" });
    inline(text, heading[0].length, spans);
    return { kind: "heading", level: heading[1].length, spans };
  }
  const task = TASK.exec(text);
  if (task) {
    const from = (task[1] ?? "").length;
    inline(text, task[0].length, spans);
    return { kind: "task", spans, task: { from, to: task[0].length, mark: from + 3, checked: task[3] !== " " } };
  }
  const list = BULLET.exec(text) ?? ORDERED.exec(text);
  if (list) {
    inline(text, list[0].length, spans);
    return { kind: BULLET.test(text) ? "bullet" : "ordered", spans };
  }
  const quote = QUOTE.exec(text);
  if (quote) {
    spans.push({ from: 0, to: quote[0].length, kind: "syntax" });
    inline(text, quote[0].length, spans);
    return { kind: "quote", spans };
  }
  inline(text, 0, spans);
  return { kind: "text", spans };
}

/** @internal Exported for its tests. Every line of a document, top to bottom. */
export function scanLines(lines: readonly string[]): LineInfo[] {
  let open = "";
  return lines.map((text) => {
    const info = scanLine(text, open);
    open = fenceAfter(text, open);
    return info;
  });
}

/** The text Return adds after this line so a list goes on, or null to end the list on an empty item. */
export function continuation(text: string): string | null | undefined {
  const task = TASK.exec(text);
  if (task) return text.length === task[0].length ? null : `${task[1] ?? ""}${task[2] ?? "-"} [ ] `;
  const bullet = BULLET.exec(text);
  if (bullet) return text.length === bullet[0].length ? null : bullet[0];
  const ordered = ORDERED.exec(text);
  if (ordered?.[2]) {
    if (text.length === ordered[0].length) return null;
    const n = Number.parseInt(ordered[2], 10) + 1;
    return `${ordered[1] ?? ""}${n}${ordered[2].slice(-1)} `;
  }
  return undefined;
}

/** CSS classes for a whole line. */
export function lineClass(info: LineInfo): string {
  if (info.kind === "heading") return `md-h md-h${info.level ?? 1}`;
  if (info.kind === "task") return info.task?.checked ? "md-task md-done" : "md-task";
  if (info.kind === "fence" || info.kind === "code") return "md-code";
  return info.kind === "text" || info.kind === "blank" ? "" : `md-${info.kind}`;
}
