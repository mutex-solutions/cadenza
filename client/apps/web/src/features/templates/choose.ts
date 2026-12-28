// The form of a block that is about to be added, or of a part that is already on a page.
import type { Client } from "@cadenza/app-transport";
import type { CatalogEntry, PostView } from "@cadenza/app-transport/api";
import { entryName, isServerName, partName, plainName } from "@cadenza/app-state";
import type { Choice } from "./BlockForm.tsx";
import { builtIn } from "./catalog.ts";
import { asText, builtin, fieldsFor, valuesFor, type Definition, type Field, type Values } from "./fields.ts";
import { dataOf, filled, single, templateOf, type Part } from "./refill.ts";

export const titleOf = (part: Part) => part.label || (isServerName(part.name) ? partName(part) : plainName(part.name));

export async function addition(client: Client, { name }: CatalogEntry): Promise<Choice> {
  const item = await client.call("catalog-item", { params: { kind: "block", name } });
  return { block: name, title: entryName(item.entry), fields: await fieldsFor(client, item), bare: builtIn(item.entry), first: {} };
}

/** What the page's template says about a part: its hint, its limit and whether it is needed. */
async function slotOf(client: Client, post: PostView, part: Part): Promise<Partial<Field>> {
  const name = templateOf(post) ?? "";
  try {
    const { entry, definition } = await client.call("catalog-item", { params: { kind: "template", name } });
    const made = post.attachments[0]?.version;
    if (!builtIn(entry) && entry.version !== made) return {};
    return (definition as Definition).slots?.find((s) => s.name === part.name) ?? {};
  } catch {
    return {}; // A template of yours may be gone. The server still checks what is saved.
  }
}

export async function correction(client: Client, post: PostView, part: Part): Promise<Choice> {
  const title = titleOf(part);
  const used = filled(part);
  if (!used) {
    const alone = single(templateOf(post), part);
    const slot = alone ? { required: true } : await slotOf(client, post, part);
    const data = dataOf(part);
    const fields = [asText({ type: "text", ...slot, ...builtin(part.block), name: "value", label: title }, data)];
    return { block: part.block, title, fields, bare: true, first: valuesFor(fields, { value: data }), changing: part };
  }
  const item = await client.call("catalog-item", { params: { kind: "block", name: used.name }, query: { version: used.version } });
  const def = (
    item.entry.version === used.version ? item.definition : item.versions.find((v) => v.version === used.version)?.definition
  ) as Definition | undefined;
  if (!def?.fields) throw Error("This version isn't available.");
  return {
    block: used.name,
    title: used.title || entryName(item.entry),
    fields: def.fields,
    bare: false,
    first: used.data as Values,
    changing: part,
  };
}
