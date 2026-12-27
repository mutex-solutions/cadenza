// What a sample is made of, read from a definition or from the sample the catalog sends with each card.
import type { CatalogEntry } from "@cadenza/app-transport/api";
import type { Definition } from "./fields.ts";

/** One part of a page: its heading, which block draws it, and what is in it. */
export interface Part {
  block?: string;
  label?: string;
  value: unknown;
}
export type Row = Record<string, unknown>;
export const isRow = (v: unknown): v is Row => typeof v === "object" && v !== null && !Array.isArray(v);

/** Built-in blocks filled as in a page. Their own examples name fields and files, not what a reader sees. */
const SAMPLES: Record<string, unknown> = {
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

/** The parts of a definition's sample. A custom block is one part: what its own sample fills in. */
export function partsOf(def: Definition, name = ""): Part[] {
  if (def.fields) return isRow(def.sample) ? [{ value: def.sample }] : [];
  if (isBuiltinBlock(name)) return [{ block: name, value: SAMPLES[name] }];
  const example = isRow(def.example) ? def.example : {};
  return (def.slots ?? [])
    .filter((s) => example[s.name] !== undefined)
    .map((s) => ({ block: s.block, label: s.label ?? "", value: example[s.name] }));
}

/**
 * The parts of a card. The catalog sends a template's sample as headings with their values as text; a sample that is
 * anything else is a drawn page, and has no parts.
 */
export function partsOfEntry(e: CatalogEntry): Part[] {
  const builtin = e.source === "builtin";
  if (e.kind === "block" && builtin && isBuiltinBlock(e.name)) return [{ block: e.name, value: SAMPLES[e.name] }];
  if (!e.html || (e.kind === "block" && !builtin)) return [];
  const body = new DOMParser().parseFromString(e.html, "text/html").body;
  const sections = [...body.children].filter((el) => el.tagName !== "STYLE");
  if (sections.some((el) => el.tagName !== "SECTION" || el.firstElementChild?.tagName !== "B")) return [];
  return sections.map((el) => {
    const label = el.firstElementChild?.textContent ?? "";
    el.firstElementChild?.remove();
    // Without a label of its own the heading is the name of the block.
    const code = /^[a-z][a-z0-9-]*$/.test(label);
    return { ...(code ? { block: label } : { label }), value: read(el.textContent ?? "") };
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

const escape = (text: string) => text.replace(/[&<>"']/g, (c) => `&#${c.charCodeAt(0)};`);
const PLACE = /\{\{([#^])([a-z][a-z0-9_]*)\}\}([\s\S]*?)\{\{\/\2\}\}|\{\{([a-z][a-z0-9_]*)\}\}/g;

/** A custom block's HTML with values in its places, for a still picture of it; pages are filled by the server. */
export function fill(html: string, data: Row): string {
  return html.replace(PLACE, (_, op: string | undefined, key: string, body: string, name: string) => {
    const value = data[op ? key : name];
    if (op === "#") return Array.isArray(value) ? value.map((row) => fill(body, isRow(row) ? row : {})).join("") : "";
    const none = value === undefined || value === null || value === "" || (Array.isArray(value) && !value.length);
    if (op) return none ? fill(body, data) : "";
    return none || typeof value === "object" ? "" : escape(String(value as string | number));
  });
}
