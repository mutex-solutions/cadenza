/**
 * A small Markdown reader for the canvas editor's Preview tab.
 * It makes plain data, never HTML, so nothing typed can run.
 */

import type { FileRef } from "@cadenza/app-transport/api";
import { attachedFile } from "./attached.ts";

/** A run of text inside a block; "\n" in it is a line's end. */
export interface Span {
  text: string;
  bold?: boolean;
  italic?: boolean;
  code?: boolean;
  /** A link's address: only http, https and mailto; any other link stays text. */
  href?: string;
}

export type MdBlock =
  | { kind: "file"; file: FileRef; alt: string }
  | { kind: "heading"; level: 1 | 2 | 3; spans: Span[] }
  | {
      kind: "list";
      ordered: boolean;
      items: Span[][];
      /** For a checklist: whether each item is done, undefined for one with no box. */ done?: (boolean | undefined)[];
    }
  | { kind: "table"; head: Span[][]; rows: Span[][][] }
  | { kind: "quote"; spans: Span[] }
  | { kind: "code"; text: string }
  | { kind: "paragraph"; spans: Span[] };

const INLINE = /(\[[^\]]+\]\([^)\s]+\)|\*\*[^*]+\*\*|`[^`]+`|\*[^*]+\*|_[^_]+_)/g;
const LINK = /^\[([^\]]+)\]\(([^)\s]+)\)$/;
const SAFE_LINK = /^(https?:\/\/|mailto:)/i;

/**
 * Splits a line into plain, bold, italic, code and link runs.
 * @internal Exported for its tests.
 */
export function inlineSpans(line: string): Span[] {
  return line
    .split(INLINE)
    .filter((part) => part !== "")
    .map((part) => {
      const link = LINK.exec(part);
      if (link) return SAFE_LINK.test(link[2] ?? "") ? { text: link[1] ?? "", href: link[2] } : { text: link[1] ?? "" };
      if (part.startsWith("**") && part.endsWith("**") && part.length > 4) return { text: part.slice(2, -2), bold: true };
      if (part.startsWith("`") && part.endsWith("`") && part.length > 2) return { text: part.slice(1, -1), code: true };
      if (/^([*_]).+\1$/s.test(part)) return { text: part.slice(1, -1), italic: true };
      return { text: part };
    });
}

const LIST_ITEM = /^\s*([-*+]|\d+[.)])\s+(.*)$/;
const TASK = /^\[([ xX])\]\s+/;
const HEADING = /^(#{1,6})\s+(.*)$/;
const STARTS_BLOCK = /^(#{1,6}\s|```|>)/;

const TABLE_RULE = /^\s*\|?\s*:?-+:?\s*(\|\s*:?-+:?\s*)*\|?\s*$/;

/** The cells of a table line: split at each | that has no backslash before it. */
function tableCells(line: string): string[] {
  const inner = line
    .trim()
    .replace(/^\|/, "")
    .replace(/(?<!\\)\|$/, "");
  return inner.split(/(?<!\\)\|/).map((c) => c.trim().replace(/\\\|/g, "|"));
}

/** True when line i is a table's header: a line with a | over a rule of dashes with as many cells. */
function startsTable(lines: string[], i: number): boolean {
  const head = lines[i] ?? "";
  const rule = lines[i + 1] ?? "";
  return head.includes("|") && rule.includes("-") && TABLE_RULE.test(rule) && tableCells(head).length === tableCells(rule).length;
}

/** The lines from `from` on while `keep` holds. */
function takeWhile(lines: string[], from: number, keep: (l: string, i: number) => boolean): string[] {
  const out: string[] = [];
  for (let i = from; i < lines.length && keep(lines[i] ?? "", i); i++) out.push(lines[i] ?? "");
  return out;
}

/** Reads the block that starts at line i; returns it and how many lines it used. */
function readBlock(lines: string[], i: number): [MdBlock, number] {
  const line = lines[i] ?? "";
  if (line.startsWith("```")) {
    const body = takeWhile(lines, i + 1, (l) => !l.startsWith("```"));
    return [{ kind: "code", text: body.join("\n") }, body.length + 2];
  }
  if (startsTable(lines, i)) {
    const head = tableCells(line);
    const body = takeWhile(lines, i + 2, (l) => l.trim() !== "" && l.includes("|"));
    // A row has as many cells as the header: extra ones are dropped, missing ones are empty.
    const row = (l: string) => head.map((_, k) => inlineSpans(tableCells(l)[k] ?? ""));
    return [{ kind: "table", head: head.map(inlineSpans), rows: body.map(row) }, body.length + 2];
  }
  const h = HEADING.exec(line);
  if (h) return [{ kind: "heading", level: Math.min(3, h[1]?.length ?? 1) as 1 | 2 | 3, spans: inlineSpans(h[2] ?? "") }, 1];
  if (LIST_ITEM.test(line)) {
    const items = takeWhile(lines, i, (l) => LIST_ITEM.test(l));
    const texts = items.map((l) => LIST_ITEM.exec(l)?.[2] ?? "");
    const done = texts.map((t) => {
      const box = TASK.exec(t);
      return box ? box[1] !== " " : undefined;
    });
    return [
      {
        kind: "list",
        ordered: /^\s*\d/.test(line),
        items: texts.map((t) => inlineSpans(t.replace(TASK, ""))),
        ...(done.some((d) => d !== undefined) && { done }),
      },
      items.length,
    ];
  }
  // A line a person typed is a line to read, as in the editor and on the page the server makes.
  if (line.startsWith(">")) {
    const quote = takeWhile(lines, i, (l) => l.startsWith(">"));
    return [{ kind: "quote", spans: inlineSpans(quote.map((l) => l.replace(/^>\s?/, "").trim()).join("\n")) }, quote.length];
  }
  const para = takeWhile(
    lines,
    i,
    (l, k) => l.trim() !== "" && !STARTS_BLOCK.test(l) && !LIST_ITEM.test(l) && !(k > i && startsTable(lines, k)),
  );
  return [{ kind: "paragraph", spans: inlineSpans(para.map((l) => l.trim()).join("\n")) }, Math.max(1, para.length)];
}

/** Reads Markdown into blocks. */
export function markdownBlocks(md: string, files: readonly FileRef[] = []): MdBlock[] {
  const lines = md.replace(/\r\n?/g, "\n").split("\n");
  const blocks: MdBlock[] = [];
  for (let i = 0; i < lines.length;) {
    if ((lines[i] ?? "").trim() === "") {
      i++;
      continue;
    }
    const image = /^!\[([^\]]*)\]\(([^)]+)\)$/.exec(lines[i]?.trim() ?? "");
    const file = image && attachedFile(files, image[2] ?? "");
    if (file) {
      blocks.push({ kind: "file", file, alt: image[1] || file.name });
      i++;
      continue;
    }
    const [block, used] = readBlock(lines, i);
    blocks.push(block);
    i += used;
  }
  return blocks;
}
