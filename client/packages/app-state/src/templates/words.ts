// What templates, blocks, fields and the parts of a page are called on a screen. The names agents use never show.
import { ApiError, errorLine } from "@cadenza/app-transport";
import type { CatalogEntry } from "@cadenza/app-transport/api";

/** A name in code as words: "ui-change" is "UI change", "week_of" is "Week of". */
export function plainName(name: string): string {
  const words = name
    .replace(/[-_]+/g, " ")
    .trim()
    .replace(/\bui\b/gi, "UI");
  return words.charAt(0).toUpperCase() + words.slice(1);
}

/** The built-in blocks whose name in code doesn't say what they are. */
const BLOCKS: Record<string, string> = {
  metrics: "Key numbers",
  webpage: "Web page",
  compare: "Before and after",
  image: "Picture",
  gallery: "Pictures",
};

/**
 * A block as a person reads it: "Key numbers", and a block of your own by its name.
 * @internal Exported for its tests.
 */
export const blockName = (block: string): string => (Object.hasOwn(BLOCKS, block) && BLOCKS[block]) || plainName(block);

/** A template or block of the catalog: its title, else its name as words. */
export const entryName = (e: Pick<CatalogEntry, "kind" | "name" | "title">): string =>
  e.title || (e.kind === "block" ? blockName(e.name) : plainName(e.name));

/** The entries that read the same as another one: a card then says the name too. */
export function namesakes(entries: readonly CatalogEntry[]): Set<CatalogEntry> {
  const called = new Map<string, CatalogEntry[]>();
  for (const e of entries) {
    const key = `${e.kind} ${entryName(e).normalize("NFC").toLowerCase()}`;
    called.set(key, [...(called.get(key) ?? []), e]);
  }
  return new Set([...called.values()].filter((same) => same.length > 1).flat());
}

/** The kinds of field a block of your own can have. */
const FIELDS: Record<string, string> = { long: "Long text", picture: "Picture", number: "Number" };

/** What goes into a field or a slot: "Text", "Long text", "Weekly numbers". titles are those of your own blocks. */
export const typeName = (type: string, titles: Record<string, string> = {}): string =>
  (Object.hasOwn(titles, type) && titles[type]) || (Object.hasOwn(FIELDS, type) && FIELDS[type]) || blockName(type);

const GROUPS: Record<string, string> = {
  yours: "Yours",
  reports: "Built in · for reports",
  decisions: "Built in · for decisions",
  changes: "Built in · for changes",
  pages: "Built in · pages and notes",
  blocks: "Built in · blocks",
};

/** The heading a group of the catalog has. */
export const groupName = (group: string): string => (Object.hasOwn(GROUPS, group) && GROUPS[group]) || plainName(group);

/** A part of a page, as its view has it. */
interface Part {
  name: string;
  label?: string;
  block?: string;
  value?: unknown;
}

/** Whether a part has only a name of the server's own, which nobody is shown. */
export const isServerName = (name: string): boolean => /^(added_\d+|block|value)$/.test(name);

/**
 * What a part of a page is called. One a person added, and the only one of a page made from a single block, has no label
 * and a name of the server's own ("added_1", "block", "value"): it is called as the block in it, by its title if it has one.
 */
export function partName({ name, label, block, value }: Part): string {
  if (label) return label;
  if (!isServerName(name)) return name;
  const own = (value as { file?: { block?: { name?: unknown; title?: unknown } } } | null | undefined)?.file?.block;
  if (own?.title && typeof own.title === "string") return own.title;
  return blockName(typeof own?.name === "string" ? own.name : (block ?? "block"));
}

/**
 * Why the page beside a form can't be shown. What the server says of its fields is written for an agent, which sends
 * them as JSON, so a person reads plain words instead.
 */
export const pageProblem = (e: unknown): string =>
  e instanceof ApiError && e.kind === "invalid" ? "This page can't be shown yet. Check what you filled in." : errorLine(e);
