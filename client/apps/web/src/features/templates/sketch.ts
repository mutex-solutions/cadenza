// The sample of a whole definition: its parts, and a custom block's own HTML filled with it.
import { isBuiltinBlock, isRow, SAMPLES, type Part, type Row } from "@cadenza/app-state";
import { valueOf, type Definition } from "./fields.ts";

/** The parts of a definition's sample. A custom block is one part: what its own sample fills in. */
export function partsOf(def: Definition, name = ""): Part[] {
  if (def.fields) return isRow(def.sample) ? [{ value: def.sample }] : [];
  if (isBuiltinBlock(name)) return [{ block: name, value: SAMPLES[name] }];
  const example = isRow(def.example) ? def.example : {};
  return (def.slots ?? [])
    .filter((s) => valueOf(example, s) !== undefined)
    .map((s) => ({ block: s.block, label: s.label ?? "", value: valueOf(example, s) }));
}

const escape = (text: string) => text.replace(/[&<>"']/g, (c) => `&#${c.charCodeAt(0)};`);
const PLACE = /\{\{([#^])([a-z][a-z0-9_]*)\}\}([\s\S]*?)\{\{\/\2\}\}|\{\{([a-z][a-z0-9_]*)\}\}/g;

/** A custom block's HTML with values in its places, for a still picture of it; pages are filled by the server. */
export function fill(html: string, data: Row): string {
  return html.replace(PLACE, (_, op: string | undefined, key: string, body: string, name: string) => {
    const value = valueOf(data, { name: op ? key : name });
    if (op === "#") return Array.isArray(value) ? value.map((row) => fill(body, isRow(row) ? row : {})).join("") : "";
    const none = value === undefined || value === null || value === "" || (Array.isArray(value) && !value.length);
    if (op) return none ? fill(body, data) : "";
    return none || typeof value === "object" ? "" : escape(String(value as string | number));
  });
}
