// What the small picture of a template or block is made of, read from the sample the catalog sends with each card.
// Each app draws it with its own views.
import type { CatalogEntry } from "@cadenza/app-transport/api";

/** One part of a page: its heading, which block draws it, and what is in it. */
export interface Part {
  block?: string;
  label?: string;
  value: unknown;
}
export type Row = Record<string, unknown>;
export const isRow = (v: unknown): v is Row => typeof v === "object" && v !== null && !Array.isArray(v);

/** Built-in blocks filled as in a page. Their own examples name fields and files, not what a reader sees. */
export const SAMPLES: Record<string, unknown> = {
  text: "## This week\n\nThe new checkout is **live for everyone**. Two small things are left for Friday.",
  callout: { tone: "warning", text: "Friday is a holiday, so the release moves to **Thursday**." },
  checklist: [
    { text: "Write the text", done: true },
    { text: "Take the pictures", done: true },
    { text: "Send it to the team", done: false },
  ],
  list: ["Fewer steps to pay", "Works offline", "Faster on old phones"],
  image: { file: {}, alt: "The new start screen" },
  gallery: [
    { file: {}, caption: "Start" },
    { file: {}, caption: "Search" },
    { file: {}, caption: "Settings" },
  ],
  compare: { before: { file: {} }, after: { file: {} }, caption: "The same screen, before and after" },
  video: { file: {} },
  chart: {
    mark: "bar",
    data: { values: [12, 18, 15, 24, 28, 31].map((y, x) => ({ x, y })) },
    encoding: { x: { field: "x" }, y: { field: "y" } },
  },
  table: {
    columns: ["Plan", "People", "Growth"],
    rows: [
      ["Free", 9100, "+2%"],
      ["Team", 3740, "+11%"],
      ["Company", 212, "+6%"],
    ],
  },
  metrics: [
    { label: "Visitors", value: 12840, before: 11920, good: "up" },
    { label: "Load time", value: 1.2, before: 1.9, unit: "s", good: "down" },
    { label: "Orders", value: 412, before: 380, good: "up" },
  ],
  code: { filename: "hello.js", code: 'const name = "you";\n\nexport function hello() {\n  return "Hello, " + name;\n}' },
  diff: { filename: "hello.js", diff: '@@\n function hello() {\n-  return "Hi";\n+  return "Hello";\n }' },
  diagram: { mermaid: "graph LR\n Idea[Idea] --> Draft[Draft]\n Draft --> Done[Done]" },
  file: { file: { name: "Budget 2027.xlsx" } },
  webpage: { file: {} },
  links: [
    { title: "How we plan a week", url: "https://example.com/plan" },
    { title: "The design in full", url: "https://example.com/design" },
  ],
  choices: [
    { title: "Now", text: "Ship it on Thursday.", pros: ["People have it sooner"], cons: ["Less testing"] },
    { title: "Next week", text: "Wait for the last test.", pros: ["Calm release"], cons: ["One more week"] },
  ],
};

const SECTION = /<section><b>([^<]*)<\/b>(?:<br\s*\/?>)?([^<]*)<\/section>\s*/g;
const SIGNS: Record<string, string> = { amp: "&", lt: "<", gt: ">", quot: '"', apos: "'" };
const plain = (html: string) =>
  html.replace(/&(?:#(\d{1,6})|(amp|lt|gt|quot|apos));/g, (_, code: string | undefined, name: string) =>
    code ? String.fromCodePoint(Number(code)) : (SIGNS[name] ?? ""),
  );

/** What the catalog sends with a card, as far as its picture needs it. */
type Card = Pick<CatalogEntry, "kind" | "name" | "source" | "html">;

/**
 * The parts of a card. The catalog sends a template's sample as headings with their values as text; a sample that is
 * anything else is a drawn page, and has no parts. Read without a DOM, as the phone has none.
 */
export function partsOfEntry(e: Card): Part[] {
  const builtin = e.source === "builtin";
  if (e.kind === "block" && builtin && isBuiltinBlock(e.name)) return [{ block: e.name, value: SAMPLES[e.name] }];
  if (!e.html || (e.kind === "block" && !builtin)) return [];
  const body = e.html.replace(/^\s*<style>[^<]*<\/style>/, "").trim();
  if (body.replace(SECTION, "")) return [];
  return Array.from(body.matchAll(SECTION), ([, heading = "", text = ""]) => {
    const label = plain(heading);
    // Without a label of its own the heading is the name of the block.
    const code = /^[a-z][a-z0-9-]*$/.test(label);
    return { ...(code ? { block: label } : { label }), value: read(plain(text)) };
  });
}
function read(text: string): unknown {
  if (!/^\s*[[{]/.test(text)) return text;
  try {
    return JSON.parse(text);
  } catch {
    return text;
  }
}

const has = (row: Row, ...keys: string[]) => keys.some((k) => k in row);
/** Whether a value has the first of these keys and no others: a block of somebody's own may use one of them too. */
const only = (row: Row, key: string, ...more: string[]) => key in row && Object.keys(row).every((k) => k === key || more.includes(k));
export const isBuiltinBlock = (block: string): boolean => Object.hasOwn(SAMPLES, block);

/** Which block draws a value: the one it is for, else the one whose shape it has. "row" is a block of somebody's own. */
export function blockOf({ block, label = "", value }: Part): string {
  if (block && isBuiltinBlock(block)) return block;
  if (Array.isArray(value)) {
    const [first] = value;
    if (!isRow(first)) return "list";
    if (has(first, "done")) return "checklist";
    if (has(first, "url")) return "links";
    if (has(first, "file")) return "gallery";
    if (only(first, "label", "value", "before", "unit", "good", "delta") && has(first, "value")) return "metrics";
    return has(first, "pros", "cons") || (has(first, "title") && has(first, "text")) ? "choices" : "rows";
  }
  if (!isRow(value)) return "text";
  if (block) return "row";
  if (only(value, "columns", "rows")) return "table";
  if (only(value, "diff", "filename")) return "diff";
  if (only(value, "code", "filename", "language")) return "code";
  if (only(value, "mermaid")) return "diagram";
  if (has(value, "encoding", "layer")) return "chart";
  if (only(value, "text", "tone")) return "callout";
  if (only(value, "before", "after", "caption") && isRow(value.before)) return "compare";
  if (!only(value, "file", "alt")) return "row";
  const name = fileName(value);
  if (/\.(mp4|webm|mov)$/i.test(name) || /video|demo/i.test(label)) return "video";
  if (/\.html?$/i.test(name)) return "webpage";
  return !name || /\.(png|jpe?g|webp|gif|avif|svg)$/i.test(name) ? "image" : "file";
}

/** The name of a sample's file without its folder; "" when the sample names none. */
export function fileName(value: unknown): string {
  const file = isRow(value) ? value.file : undefined;
  const name = typeof file === "string" ? file : isRow(file) && typeof file.name === "string" ? file.name : "";
  return name.startsWith("<") ? "" : (name.split("/").at(-1) ?? "");
}

/** 12,840 or 1.235. By hand: toLocaleString takes a phone some milliseconds each time, and a catalog has many numbers. */
function numberWords(n: number): string {
  const [whole = "", part] = String(Math.round(n * 1000) / 1000).split(".");
  return whole.replace(/\B(?=(\d{3})+$)/g, ",") + (part ? `.${part}` : "");
}
/** A value as a reader sees it; "" for one that isn't words or a number. */
export const said = (v: unknown): string =>
  typeof v === "number" ? numberWords(v) : typeof v === "string" || typeof v === "boolean" ? String(v) : "";
export const rowsOf = (v: unknown): Row[] => (Array.isArray(v) ? v.filter(isRow) : []);
export const linesOf = (v: unknown): string[] => (Array.isArray(v) ? v.map(said).filter(Boolean) : []);

/** How far a number moved since before, and whether that is good: "" when nobody said. */
export function changeOf({ value, before, good }: Row): { change: string; tone: "" | "good" | "bad" } {
  const number = (v: unknown) => parseFloat(said(v).replace(/,/g, ""));
  const [now, was] = [number(value), number(before)];
  const by = was ? Math.round(((now - was) / Math.abs(was)) * 100) : NaN;
  if (!Number.isFinite(by) || !by) return { change: "", tone: "" };
  const change = `${by > 0 ? "+" : "−"}${Math.abs(by)}%`;
  return { change, tone: good === "up" || good === "down" ? (by > 0 === (good === "up") ? "good" : "bad") : "" };
}

/** The values of somebody's own block: its first words as the title, then its lists and pictures, then the rest. */
export function ownValues(row: Row): { value: unknown; title: boolean }[] {
  const all = Object.values(row).filter((v) => (typeof v === "object" ? v !== null : said(v)));
  const first = all.find((v) => typeof v === "string");
  const rank = (v: unknown) => (v === first ? 0 : typeof v === "object" ? 1 : 2);
  return all.sort((a, b) => rank(a) - rank(b)).map((value, i) => ({ value, title: i === 0 && value === first }));
}

/** Rows of a list nobody knows the shape of: numbers with their names as cards, anything else as the cells of a table. */
export function cardsOf(rows: Row[]): { cards?: { name: string; value: string; change: string }[]; cells: string[][] } {
  const cells = rows.map((r) => Object.values(r).map(said).filter(Boolean).slice(0, 4));
  const isNumber = (text: string) => /^\D{0,3}\d[\d\s.,]*\D{0,4}$/.test(text);
  if (!cells.every((c) => c.length < 4 && c.some(isNumber) && c.some((t) => !isNumber(t)))) return { cells };
  const cards = cells.map((c) => {
    const [value = "", change = ""] = c.filter(isNumber);
    return { name: c.find((t) => !isNumber(t)) ?? "", value, change };
  });
  return { cards, cells };
}

/** The lines of a change that say what went and what came, without those that say where. */
export const diffLines = (diff: string): string[] => diff.split("\n").filter((l) => l && !/^(---|\+\+\+|@@|diff |index )/.test(l));
