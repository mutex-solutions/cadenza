// Descriptions from the source, never sample values. A slot can itself be a block with named fields.
import type { Client } from "@cadenza/app-transport";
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
  [key: string]: string | FileRef | Answers[] | undefined;
}
interface Definition {
  fields?: PageField[];
  slots?: Slot[];
}

// A row is edited one field at a time. Only a table or a chart takes a complete specification.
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
  chart: "json",
  table: "json",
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

export function pageData(fields: PageField[], answers: Answers): Record<string, unknown> {
  const data: Record<string, unknown> = {};
  for (const field of fields) {
    const { name, type } = field;
    const value = Object.hasOwn(answers, name) ? answers[name] : undefined;
    if (!value || (Array.isArray(value) && !value.length)) {
      if (field.required) throw new Error(`Fill in ${field.label || name}.`);
      continue;
    }
    if (Array.isArray(value)) {
      const rows = value.map((row) => pageData(field.fields ?? [], row));
      if (type === "compare") data[name] = Object.fromEntries(Object.entries(rows[0] ?? {}).map(([side, file]) => [side, { file }]));
      else if (type === "group") {
        if (rows[0] && Object.keys(rows[0]).length) data[name] = rows[0];
      } else data[name] = rows;
    } else if (typeof value !== "string") data[name] = type === "picture" ? value : { file: value };
    else if (type === "number") {
      if (!value.trim() || !Number.isFinite(Number(value))) throw new Error(`Enter a number for ${field.label || name}.`);
      data[name] = Number(value);
    } else if (type === "json") {
      try {
        data[name] = JSON.parse(value);
      } catch {
        throw new Error(`Check the JSON for ${field.label || name}.`);
      }
    } else if (type === "lines") data[name] = value.split("\n").filter(Boolean);
    else if (type === "check") data[name] = value === "yes";
    else if (type === "callout") data[name] = { text: value, tone: "info" };
    else if (type === "code" || type === "diff" || type === "diagram") data[name] = { [type === "diagram" ? "mermaid" : type]: value };
    else data[name] = value;
  }
  return data;
}
