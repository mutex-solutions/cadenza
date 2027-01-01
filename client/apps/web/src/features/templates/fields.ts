// The definition describes inputs. The sample is never a starting value.
import { readJson, writeJson, written, type Client } from "@cadenza/app-transport";
import type { CatalogItem } from "@cadenza/app-transport/api";
import { cellText, cellsData, cellsOf, cellsProblem, noCells, plainName, type Cells } from "@cadenza/app-state";
import { drawableCells } from "@cadenza/app-state/web";
import { S } from "@cadenza/strings";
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
  /** The block it is in is nothing without it. The whole block may stay empty all the same. */
  core?: boolean;
}
export interface Definition {
  title?: string;
  fields?: Field[];
  slots?: (Field & { block: string })[];
  html?: string;
  css?: string;
  guide?: string;
  sample?: unknown;
  example?: unknown;
}
/** The kinds of field that hold a file. */
const FILES = ["picture", "video", "webpage", "file"];
export type Values = Record<string, unknown>;
/** What was filled in for a field. A field may be called "constructor", which every object has. */
export const valueOf = (values: Values, { name }: Pick<Field, "name">): unknown => (Object.hasOwn(values, name) ? values[name] : undefined);
const field = (name: string, type = "text"): Field => ({ name, type });
const file = (type: string): Field => ({ ...field("file", type), core: true });
const picture: Field = { ...file("picture"), label: "Picture" };
const image = [picture, { ...field("alt"), label: "Description" }];
const records: Record<string, Field[]> = {
  image,
  video: [file("video")],
  file: [file("file")],
  webpage: [file("webpage")],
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
    field("value", "figure"),
    field("before", "figure"),
    { ...field("delta", "figure"), label: "Change" },
    field("unit"),
    { name: "good", type: "choice", choices: ["up", "down"] },
  ],
  choices: [field("title"), field("text", "long"), field("pros", "lines"), field("cons", "lines")],
};
/** What a built-in block takes: also the part of a page that holds one. */
export function builtin(block: string): Partial<Field> | undefined {
  if (Object.hasOwn(records, block)) return { type: "record", fields: records[block] };
  if (Object.hasOwn(lists, block)) return { type: "list", fields: lists[block] };
  if (block === "text") return { type: "long" };
  if (block === "list") return { type: "lines", hint: "One item per line" };
  if (block === "chart" || block === "table") return { type: block };
}
/** A template's own block, in the version the template keeps: it can be an earlier one than the one in use. */
export async function blockOfTemplate(client: Client, name: string, kept: CatalogItem["blocks"]): Promise<Definition> {
  const version = kept?.find((b) => b.name === name)?.version;
  const item = await client.call("catalog-item", { params: { kind: "block", name }, query: version ? { version } : undefined });
  return ((version && item.versions.find((v) => v.version === version)?.definition) || item.definition) as Definition;
}
export async function fieldsFor(client: Client, item: CatalogItem): Promise<Field[]> {
  const def = item.definition as Definition;
  if (def.fields) return def.fields;
  if (item.entry.kind === "block") return [{ name: "value", type: "json", ...builtin(item.entry.name) }];
  const requests = new Map<string, Promise<Definition>>();
  return Promise.all(
    (def.slots ?? []).map(async (slot) => {
      const shape = builtin(slot.block);
      if (shape) return { ...slot, ...shape };
      const next = requests.get(slot.block) ?? blockOfTemplate(client, slot.block, item.blocks);
      requests.set(slot.block, next);
      return { ...slot, type: "record", fields: (await next).fields };
    }),
  );
}
/** Of answers kept from another day, those the fields still take: a template's field can have changed its kind since. */
export function fitting(fields: Field[], values: Values): Values {
  const fits = (f: Field, v: unknown) => {
    if (f.type === "list") return Array.isArray(v);
    return (typeof v === "object" && v !== null && !Array.isArray(v)) === [...GRIDS, ...FILES, "record"].includes(f.type);
  };
  return Object.fromEntries(
    fields.flatMap((f): [string, unknown][] => {
      const v = valueOf(values, f);
      if (v === undefined || v === null || !fits(f, v)) return [];
      if (f.type === "record") return [[f.name, fitting(f.fields ?? [], v as Values)]];
      if (f.type === "list") return [[f.name, (v as Values[]).map((row) => fitting(f.fields ?? [], row))]];
      return [[f.name, v]];
    }),
  );
}
const GRIDS = ["table", "chart"];
/** Nothing was filled in. */
const empty = (f: Field, v: unknown) =>
  v === undefined || v === "" || (Array.isArray(v) && !v.length) || (GRIDS.includes(f.type) && noCells(v as Cells));
/** Something was filled in, but not what the field takes. */
export const wrong = (f: Field, values: Values): boolean =>
  !empty(f, valueOf(values, f)) && [...GRIDS, "json"].includes(f.type) && !complete([f], values);
const begun = (fields: Field[], values: Values): boolean =>
  fields.some((f) => (f.type === "record" ? begun(f.fields ?? [], (valueOf(values, f) ?? {}) as Values) : !empty(f, valueOf(values, f))));
/** A description without its picture. */
const coreless = (fields: Field[], values: Values): boolean => fields.some((f) => f.core && empty(f, valueOf(values, f)));
export function complete(fields: Field[], values: Values): boolean {
  return fields.every((f) => {
    const v = valueOf(values, f);
    if (empty(f, v)) return !f.required;
    if (GRIDS.includes(f.type)) return !cellsProblem(v as Cells, f.max);
    const inside = f.fields ?? [];
    if (f.type === "record") return complete(inside, v as Values) && !(begun(inside, v as Values) && coreless(inside, v as Values));
    if (f.type === "list") return (v as Values[]).every((row) => complete(inside, row) && !coreless(inside, row));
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
/** What the page beside the form shows meanwhile: cells that aren't right yet as far as they go, and no part that can't be drawn. */
export function shownWhileTyping(fields: Field[], values: Values): Values {
  const shown = { ...values };
  for (const f of fields) {
    if (!wrong(f, values)) continue;
    if (GRIDS.includes(f.type)) shown[f.name] = drawableCells(valueOf(values, f) as Cells);
    if (wrong(f, shown)) delete shown[f.name];
  }
  return shown;
}
/** A chart that is on a page and was not made of cells is changed as the text it is. */
export const asText = (f: Field, data: unknown): Field =>
  f.type === "chart" && !cellsOf("chart", data) ? { ...f, type: "json", hint: S.templates.agentChart } : f;
/** The answers a form starts with for data that is already on a page: the way back from dataFor. */
export function valuesFor(fields: Field[], data: Values): Values {
  const values: Values = {};
  for (const f of fields) {
    const v = valueOf(data, f);
    if (v === undefined || v === null) continue;
    switch (f.type) {
      case "table":
      case "chart":
        values[f.name] = cellsOf(f.type, v);
        break;
      case "json":
        values[f.name] = writeJson(v);
        break;
      case "lines":
        // One line each, as they are typed: a line break inside an item would make two of it.
        values[f.name] = (v as unknown[]).map((line) => String(line).replace(/\s+/g, (gap) => (gap.includes("\n") ? " " : gap))).join("\n");
        break;
      case "record":
        values[f.name] = valuesFor(f.fields ?? [], v as Values);
        break;
      case "list":
        values[f.name] = (v as Values[]).map((row) => valuesFor(f.fields ?? [], row));
        break;
      default:
        values[f.name] = v;
    }
  }
  return values;
}
export function dataFor(fields: Field[], values: Values): Values {
  const data: Values = {};
  for (const f of fields) {
    const v = valueOf(values, f);
    if (empty(f, v)) continue;
    switch (f.type) {
      case "table":
      case "chart":
        data[f.name] = cellsData(v as Cells);
        break;
      case "json":
        data[f.name] = readJson(String(v));
        break;
      case "figure":
        // "120" is a number and "₫412M" is words; both are drawn as they stand.
        data[f.name] = String(Number(v)) === v ? Number(v) : v;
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
/** What was filled in as text to copy: a line for each answer, under the name of its field. */
export function asLines(fields: Field[], values: Values): string {
  return fields
    .flatMap((f) => {
      const v = valueOf(values, f);
      if (empty(f, v) || v === null || v === false) return [];
      const name = f.label || plainName(f.name);
      if (f.type === "record") return [asLines(f.fields ?? [], v as Values)];
      if (f.type === "list") return (v as Values[]).map((row) => asLines(f.fields ?? [], row));
      if (GRIDS.includes(f.type)) return [`${name}:\n${(v as Cells).grid.map((row) => row.map(cellText).join("\t")).join("\n")}`];
      if (FILES.includes(f.type)) return [`${name}: ${(v as { name?: string }).name ?? ""}`];
      return [`${name}: ${typeof v === "string" ? written(v) : JSON.stringify(v)}`];
    })
    .filter(Boolean)
    .join("\n");
}
