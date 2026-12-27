// Only the original slots are inputs. The server carries inserted parts across a refill.
import type { BlockUse } from "@cadenza/app-transport/api";
export interface Part {
  name: string;
  label?: string;
  block: string;
  added?: boolean;
  value: unknown;
}
export function filled(part: Part): BlockUse | undefined {
  return part.block === "webpage" ? (part.value as { file?: { block?: BlockUse } })?.file?.block : undefined;
}
// The rendered view pairs Markdown with its HTML. Use only the original Markdown.
function original(value: unknown): unknown {
  if (!value || typeof value !== "object") return value;
  if (Array.isArray(value)) return value.map(original);
  if ("md" in value && typeof value.md === "string" && "html" in value) return value.md;
  return Object.fromEntries(Object.entries(value).map(([k, v]) => [k, original(v)]));
}
export function refill(template: string | undefined, parts: Part[], changed: Part, data: unknown) {
  if (template === filled(changed)?.name) return data;
  return Object.fromEntries(
    parts
      .filter((p) => !p.added)
      .map((p) => [p.name, p === changed ? data : (filled(p)?.data ?? (p.block === "chart" ? p.value : original(p.value)))]),
  );
}
