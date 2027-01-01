// Descriptions from the source, never sample values. A slot can itself be a block with named fields.
import { PlainError, exactNumber, readJson, type Client } from "@cadenza/app-transport";
import { cellsData, cellsProblem, noCells, type Cells } from "@cadenza/app-state";
import type { CatalogEntry, FileRef } from "@cadenza/app-transport/api";

export interface PageField {
  name: string;
  label?: string;
  hint?: string;
  required?: boolean;
  max?: number;
  type: string;
  choices?: string[];
  fields?: PageField[];
}
type Slot = Omit<PageField, "type"> & { block: string };
export interface Answers {
  [key: string]: string | FileRef | Answers[] | Cells | undefined;
}
interface Definition {
  fields?: PageField[];
  slots?: Slot[];
}

// A row is edited one field at a time.
const input = (name: string, label: string, type = "text"): PageField => ({ name, label, type });
const picture = (name: string): PageField => input(name, name, "picture");
const rows: Record<string, PageField[]> = {
  links: [input("title", "Link title"), input("url", "URL", "link")],
  metrics: [
    input("label", "Label"),
    input("value", "Value", "number"),
    input("before", "Before", "number"),
    input("unit", "Unit"),
    { ...input("good", "Better when", "choice"), choices: ["up", "down"] },
  ],
  choices: [input("title", "Option"), input("text", "Details", "long"), input("pros", "Pros", "lines"), input("cons", "Cons", "lines")],
  checklist: [input("text", "Task"), input("done", "Done", "check")],
  gallery: [picture("file"), input("alt", "Description"), input("caption", "Caption")],
};
const shapes: Record<string, string> = {
  text: "long",
  list: "lines",
  callout: "callout",
  image: "image",
  compare: "compare",
  video: "video",
  file: "file",
  webpage: "webpage",
  code: "code",
  diff: "diff",
  diagram: "diagram",
  chart: "chart",
  table: "table",
};
export async function pageFields(client: Client, { kind, name }: CatalogEntry): Promise<PageField[]> {
  const item = await client.call("catalog-item", { params: { kind, name } });
  const def = item.definition as Definition;
  // A template can keep an earlier version of its block than the one in use.
  const get = async (name: string) => {
    const version = item.blocks?.find((b) => b.name === name)?.version;
    const block = await client.call("catalog-item", { params: { kind: "block", name }, query: version ? { version } : undefined });
    const kept = version && block.versions.find((v) => v.version === version)?.definition;
    return (kept || block.definition) as Definition;
  };
  if (def.fields) return def.fields;
  const blocks = new Map<string, Promise<Definition>>();
  return Promise.all(
    (def.slots ?? []).map(async (slot): Promise<PageField> => {
      if (Object.hasOwn(rows, slot.block)) return { ...slot, type: "list", fields: rows[slot.block] };
      const type = Object.hasOwn(shapes, slot.block) ? shapes[slot.block] : undefined;
      if (type === "compare") return { ...slot, type, fields: [picture("before"), picture("after")] };
      if (type) return { ...slot, type };
      if (!blocks.has(slot.block)) blocks.set(slot.block, get(slot.block));
      return { ...slot, type: "group", fields: (await blocks.get(slot.block))?.fields };
    }),
  );
}

export const FILES = ["picture", "image", "video", "file", "webpage"];
export const isCells = (value: Answers[string]): value is Cells => typeof value === "object" && "grid" in value;

/** Of answers kept from another day, those the fields still take: a field can have changed its kind since. */
export function fitting(fields: PageField[], answers: Answers): Answers {
  return Object.fromEntries(
    fields.flatMap((f): [string, Answers[string]][] => {
      const v = Object.hasOwn(answers, f.name) ? answers[f.name] : undefined;
      if (Array.isArray(v)) return f.fields ? [[f.name, v.map((row) => fitting(f.fields ?? [], row))]] : [];
      const kind = isCells(v) ? ["table", "chart"].includes(f.type) : typeof v === "object" ? FILES.includes(f.type) : undefined;
      const plain = typeof v === "string" && !f.fields && ![...FILES, "table", "chart"].includes(f.type);
      return (kind ?? plain) ? [[f.name, v]] : [];
    }),
  );
}

export function pageData(fields: PageField[], answers: Answers): Record<string, unknown> {
  const data: Record<string, unknown> = {};
  for (const field of fields) {
    const { name, type } = field;
    const value = Object.hasOwn(answers, name) ? answers[name] : undefined;
    if (!value || (Array.isArray(value) && !value.length) || (isCells(value) && noCells(value))) {
      if (field.required) throw new PlainError(`Fill in ${field.label || name}.`);
      continue;
    }
    if (Array.isArray(value)) {
      const rows = value.map((row) => pageData(field.fields ?? [], row));
      if (type === "compare") data[name] = Object.fromEntries(Object.entries(rows[0] ?? {}).map(([side, file]) => [side, { file }]));
      else if (type === "group") {
        if (rows[0] && Object.keys(rows[0]).length) data[name] = rows[0];
      } else data[name] = rows;
    } else if (isCells(value)) {
      const problem = cellsProblem(value, field.max);
      if (problem) throw new PlainError(`${field.label || name}: ${problem}`);
      data[name] = cellsData(value);
    } else if (typeof value !== "string") data[name] = type === "picture" ? value : { file: value };
    else if (type === "number") {
      if (!value.trim() || !Number.isFinite(Number(value))) throw new PlainError(`Enter a number for ${field.label || name}.`);
      data[name] = exactNumber(value.trim());
    } else if (type === "json") {
      try {
        data[name] = readJson(value);
      } catch {
        throw new PlainError(`Check the JSON for ${field.label || name}.`);
      }
    } else if (type === "lines") data[name] = value.split("\n").filter(Boolean);
    else if (type === "check") data[name] = value === "yes";
    else if (type === "callout") data[name] = { text: value, tone: "info" };
    else if (type === "code" || type === "diff" || type === "diagram") data[name] = { [type === "diagram" ? "mermaid" : type]: value };
    else data[name] = value;
  }
  return data;
}
