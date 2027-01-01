// The little of Markdown, charts and diagrams that a still sample shows. Real pages are drawn by the viewer.
import { written } from "@cadenza/app-transport";
import { isRow, type Row } from "./sketch.ts";

export interface Run {
  kind?: "b" | "code";
  text: string;
}
const RUN = /\*\*(.+?)\*\*|`([^`]+)`|!?\[([^\]]*)\]\([^)]*\)|(?<![\w*])[*_]([^*_\s](?:[^*_]*[^*_\s])?)[*_](?![\w*])/g;

/** Splits a line into its words, bold words and code. */
export function inline(text: string): Run[] {
  const runs: Run[] = [];
  let from = 0;
  for (const m of text.matchAll(RUN)) {
    if (m.index > from) runs.push({ text: text.slice(from, m.index) });
    const [all, bold, code, link, soft] = m;
    if (bold) runs.push({ kind: "b", text: bold });
    else if (code) runs.push({ kind: "code", text: code });
    else runs.push({ text: link || soft || "" });
    from = m.index + all.length;
  }
  if (from < text.length) runs.push({ text: text.slice(from) });
  return runs;
}

/** The lines of a text with what each is: a heading, a point of a list, or plain words. */
export function textLines(text: string): { kind?: "h" | "li"; text: string }[] {
  return text
    .split("\n")
    .map((l) => l.trim())
    .filter((l) => l && !/^(```|---+$|\|?[\s:|-]+$)/.test(l))
    .map((line) => {
      const [, sign = "", rest = line] = /^(#{1,6}|[-*+]|\d+[.)]|>)\s+(.*)$/.exec(line) ?? [];
      if (sign.startsWith("#")) return { kind: "h", text: rest };
      return sign && sign !== ">" ? { kind: "li", text: rest } : { text: rest };
    });
}

/** A chart's outline: each point from 0 to 1, as a line or as bars. */
export function chartShape(spec: Row): { line: boolean; points: number[] } {
  const layer: unknown = Array.isArray(spec.layer) ? spec.layer[0] : undefined;
  const one = isRow(layer) ? { ...spec, ...layer } : spec;
  const mark = isRow(one.mark) ? one.mark.type : one.mark;
  const data = isRow(one.data) ? one.data : isRow(spec.data) ? spec.data : {};
  const encoding = isRow(one.encoding) ? one.encoding : {};
  const line = typeof mark === "string" && ["line", "area", "point", "trail"].includes(mark);
  const numbers = (axis: unknown) => {
    const field = isRow(axis) && typeof axis.field === "string" ? axis.field : "";
    return (Array.isArray(data.values) ? data.values.slice(0, 24) : []).map((v) => {
      const value: unknown = isRow(v) ? v[field] : v;
      return typeof value === "number" || typeof value === "string" ? Number(written(value)) : NaN;
    });
  };
  const found = [encoding.y, encoding.x].map(numbers).find((n) => n.length && n.every(Number.isFinite)) ?? [3, 5, 4, 7, 6];
  const top = Math.max(...found);
  const low = line ? Math.min(...found) : Math.min(0, ...found);
  return { line, points: found.map((n) => 0.04 + (0.96 * (n - low)) / (top - low || 1)) };
}

const NODE = String.raw`([\w-]+?)(?:[[({]+"?([^\])}"]+)"?[\])}]+)?`;
const ARROW = new RegExp(String.raw`^\s*${NODE}\s*[-=.]+(?:>>?|x|\))?\s*(?:\|[^|]*\|\s*)?${NODE}\s*(?:$|[;:])`);

/** The first things a diagram joins, by what they are called. */
export function nodesOf(mermaid: string): string[] {
  const names = new Map<string, string>();
  for (const line of mermaid.split(/[\n;]/)) {
    const m = ARROW.exec(line);
    if (!m) continue;
    for (const [id, label] of [m.slice(1, 3), m.slice(3, 5)]) if (id && (label || !names.has(id))) names.set(id, label || id);
  }
  return names.size ? [...new Set(names.values())].slice(0, 4) : ["Start", "Step", "End"];
}
