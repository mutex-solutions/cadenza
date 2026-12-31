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
/** Quote and list signs, one inside the other, and those of a heading. */
const SIGNS = /^(?:\s{0,3}>[ \t]?|\s*(?:[-*+]|\d{1,9}[.)])[ \t]+(?:\[[ xX]\][ \t]+)?)*(?:\s{0,3}#{1,6}[ \t]+)?/;
const IMAGE = /^!\[([^\]]*)\]\(([^)\s]+)\)[ \t\r]*$/;
// Check the opener separately: only a valid opener tells us a closing mark is missing.
const PAIRS = [
  [/(?<![*_])(?:\*\*\*|___)(?=[^\s*_])/uy, /(\*\*\*|___).+?(?<=[^\s*_])\1(?![*_])/uy, "strong", "em"],
  [/(?:\*\*|__)(?=\S)/uy, /(\*\*|__).+?(?<=\S)\1/uy, "strong"],
  [/~~(?=\S)/uy, /~~.+?(?<=\S)~~/uy, "strike"],
  [/(?<![\p{L}\p{N}_*])[*_](?=\S)/uy, /([*_]).+?(?<=\S)\1(?![\p{L}\p{N}_*])/uy, "em"],
] as const;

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
  const tokens = /`+|\[|[*_~]/gu;
  const missing = new Map<string, number>();
  const lineEnd = /[\r\n\u2028\u2029]/g;
  let bracket = -1;
  let addressEnd = -1;
  function pair(at: number, end: number, size: number, ...kinds: SpanKind[]) {
    spans.push({ from: at, to: at + size, kind: "syntax" });
    for (const kind of kinds) spans.push({ from: at + size, to: end - size, kind });
    spans.push({ from: end - size, to: end, kind: "syntax" });
    tokens.lastIndex = end;
  }
  tokens.lastIndex = start;
  for (let m = tokens.exec(text); m; m = tokens.exec(text)) {
    const at = m.index;
    const next = tokens.lastIndex;
    if (m[0].startsWith("`")) {
      // A shorter closing run pairs with the tail of the opening run.
      const close = text.indexOf("`", next);
      if (close < 0) continue;
      let size = 1;
      while (size < m[0].length && text[close + size] === "`") size++;
      pair(next - size, close + size, size, "code");
    } else if (m[0] === "[") {
      // Each closing bracket and address boundary is sought only once.
      if (bracket < next) {
        bracket = text.indexOf("]", next);
        if (bracket < 0) bracket = text.length;
      }
      if (bracket === next || text[bracket + 1] !== "(") continue;
      if (addressEnd < bracket + 2) {
        const end = /[)\s]/g;
        end.lastIndex = bracket + 2;
        addressEnd = end.exec(text)?.index ?? text.length;
      }
      if (addressEnd === bracket + 2 || text[addressEnd] !== ")") continue;
      tokens.lastIndex = addressEnd + 1;
      spans.push({ from: at, to: next, kind: "syntax" });
      spans.push({ from: next, to: bracket, kind: "link" });
      spans.push({ from: bracket, to: tokens.lastIndex, kind: "syntax" });
    } else {
      for (const [open, whole, ...kinds] of PAIRS) {
        open.lastIndex = at;
        const mark = open.exec(text)?.[0];
        if (!mark || at < (missing.get(mark) ?? 0)) continue;
        whole.lastIndex = at;
        if (whole.test(text)) {
          pair(at, whole.lastIndex, mark.length, ...kinds);
          break;
        }
        // No closer remains for this mark. Don't search the same suffix again.
        lineEnd.lastIndex = at;
        missing.set(mark, lineEnd.exec(text)?.index ?? text.length);
      }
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

/** Where the words of a line begin, after the signs that make it a list, a quote or a heading. */
export function textStart(text: string): number {
  return SIGNS.exec(text)?.[0].length ?? 0;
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
