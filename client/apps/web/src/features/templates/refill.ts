// Only the original slots are inputs. The server carries inserted parts across a refill.
import type { BlockUse, FileRef, PostView } from "@cadenza/app-transport/api";
import { builtin } from "./fields.ts";
/** What a filled block goes into: a note at its cursor, or a page. */
export type Target =
  | { id?: string; insert: (file: FileRef, label: string) => void; /** Once the dialog is gone: takes the focus. */ inserted?: () => void }
  | { id: string; post: PostView; refresh: () => void };
export interface Part {
  name: string;
  label?: string;
  block: string;
  added?: boolean;
  value: unknown;
}
export const templateOf = (post: PostView) => post.attachments[0]?.template;
export const partsOf = (post: PostView): Part[] => (post.attachments[0]?.data as { slots?: Part[] } | undefined)?.slots ?? [];
export function filled(part: Part): BlockUse | undefined {
  return part.block === "webpage" ? (part.value as { file?: { block?: BlockUse } })?.file?.block : undefined;
}
/** Whether a part has a form: parts somebody added have none, and neither has a page an agent laid out itself. */
export const editable = (post: PostView, part: Part) =>
  !part.added && templateOf(post) !== "@pages" && !!(filled(part) ?? builtin(part.block));
// The rendered view pairs Markdown with its HTML. Use only the original Markdown.
function original(value: unknown): unknown {
  if (!value || typeof value !== "object") return value;
  if (Array.isArray(value)) return value.map(original);
  if ("md" in value && typeof value.md === "string" && "html" in value) return value.md;
  return Object.fromEntries(Object.entries(value).map(([k, v]) => [k, original(v)]));
}
/** What a part was filled with. */
export const dataOf = (p: Part): unknown => filled(p)?.data ?? (p.block === "chart" ? p.value : original(p.value));
/** A page of one block holds that block's data itself, without names of parts. */
export const single = (template: string | undefined, part: Part) => template === (filled(part)?.name ?? part.block);
export function refill(post: PostView, changed: Part, data: unknown) {
  if (single(templateOf(post), changed)) return data;
  const parts = partsOf(post).filter((p) => !p.added);
  return { ...Object.fromEntries(parts.map((p) => [p.name, dataOf(p)])), [changed.name]: data };
}
