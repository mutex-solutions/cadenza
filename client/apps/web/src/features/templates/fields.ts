// The definition describes inputs. The sample is never a starting value.
import type { Client } from "@cadenza/app-transport";
import type { CatalogItem } from "@cadenza/app-transport/api";
export interface Field {
  name: string;
  label?: string;
  hint?: string;
  type: string;
  required?: boolean;
  choices?: string[];
  fields?: Field[];
  max?: number;
  block?: string;
}
export interface Definition {
  fields?: Field[];
  slots?: (Field & { block: string })[];
  html?: string;
  css?: string;
  guide?: string;
  sample?: unknown;
  example?: unknown;
}
export type Values = Record<string, unknown>;
const field = (name: string, type = "text"): Field => ({ name, type });
const picture = field("file", "picture");
const image = [picture, field("alt")];
const records: Record<string, Field[]> = {
  image,
  video: [field("file", "video")],
  file: [field("file", "file")],
  webpage: [field("file", "webpage")],
  callout: [{ name: "tone", type: "choice", choices: ["info", "success", "warning", "danger"] }, field("text", "long")],
  code: [field("language"), field("filename"), field("code", "long")],
  diff: [field("filename"), field("diff", "long")],
  diagram: [field("mermaid", "long")],
  compare: [{ name: "before", type: "record", fields: image }, { name: "after", type: "record", fields: image }, field("caption")],
};
const lists: Record<string, Field[]> = {
  gallery: [...image, field("caption")],
  checklist: [field("text"), field("done", "boolean")],
  links: [field("title"), field("url", "link")],
  metrics: [
    field("label"),
    field("value", "number"),
    field("before", "number"),
    field("unit"),
    { name: "good", type: "choice", choices: ["up", "down"] },
  ],
  choices: [field("title"), field("text", "long"), field("pros", "lines"), field("cons", "lines")],
};
function builtin(block: string): Partial<Field> | undefined {
  if (Object.hasOwn(records, block)) return { type: "record", fields: records[block] };
  if (Object.hasOwn(lists, block)) return { type: "list", fields: lists[block] };
  if (block === "text") return { type: "long" };
  if (block === "list") return { type: "lines", hint: "One item per line" };
  if (block === "chart" || block === "table") return { type: "json", hint: block === "table" ? 'JSON: {"columns":[],"rows":[]}' : "JSON" };
}
export async function fieldsFor(client: Client, item: CatalogItem): Promise<Field[]> {
  const def = item.definition as Definition;
  if (def.fields) return def.fields;
  if (item.entry.kind === "block") return [{ name: "value", type: "json", ...builtin(item.entry.name) }];
  const requests = new Map<string, Promise<CatalogItem>>();
  return Promise.all(
    (def.slots ?? []).map(async (slot) => {
      const shape = builtin(slot.block);
      if (shape) return { ...slot, ...shape };
      // A template can keep an earlier version of its block than the one in use.
      const version = item.blocks?.find((b) => b.name === slot.block)?.version;
      const next =
        requests.get(slot.block) ??
        client.call("catalog-item", { params: { kind: "block", name: slot.block }, query: version ? { version } : undefined });
      requests.set(slot.block, next);
      const block = await next;
      const kept = version && block.versions.find((v) => v.version === version)?.definition;
      return { ...slot, type: "record", fields: ((kept || block.definition) as Definition).fields };
    }),
  );
}
export function complete(fields: Field[], values: Values): boolean {
  return fields.every((f) => {
    const v = values[f.name];
    if (v === undefined || v === "" || (Array.isArray(v) && !v.length)) return !f.required;
    if (f.type === "record") return complete(f.fields ?? [], v as Values);
    if (f.type === "list") return (v as Values[]).every((row) => complete(f.fields ?? [], row));
    if (f.type === "json") {
      try {
        JSON.parse(String(v));
      } catch {
        return false;
      }
    }
    return true;
  });
}
export function dataFor(fields: Field[], values: Values): Values {
  const data: Values = {};
  for (const f of fields) {
    const v = values[f.name];
    if (v === undefined || v === "" || (Array.isArray(v) && !v.length)) continue;
    switch (f.type) {
      case "json":
        data[f.name] = JSON.parse(String(v));
        break;
      case "lines":
        data[f.name] = String(v).split("\n").filter(Boolean);
        break;
      case "record": {
        const child = dataFor(f.fields ?? [], v as Values);
        if (Object.keys(child).length) data[f.name] = child;
        break;
      }
      case "list":
        data[f.name] = (v as Values[]).map((row) => dataFor(f.fields ?? [], row));
        break;
      default:
        data[f.name] = v;
    }
  }
  return data;
}
