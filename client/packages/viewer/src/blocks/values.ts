/** Reading untyped block data safely: objects, arrays, strings and numbers. */
import { isExact, written } from "@cadenza/app-transport";

export type Obj = Record<string, unknown>;

export const obj = (v: unknown): Obj => (typeof v === "object" && v !== null && !Array.isArray(v) ? (v as Obj) : {});

export const arr = (v: unknown): unknown[] => (Array.isArray(v) ? v : []);

/** Also one with more digits than a JavaScript number holds. */
export const isNumber = (v: unknown): boolean => typeof v === "number" || isExact(v);

export const str = (v: unknown): string => (typeof v === "string" ? v : "");

/** A number from a metric value: 120, "3.1%", "812 KB". */
export function num(v: unknown): number | undefined {
  if (typeof v === "number") return v;
  if (typeof v === "string") {
    const n = parseFloat(written(v).replace(/,/g, ""));
    return Number.isFinite(n) ? n : undefined;
  }
  return undefined;
}
