/** What may stand in a card's fields. What is typed is never part of a sentence or an error here. */
import type { AskedField, SignedRequest } from "./parts.ts";
import { isPasskey } from "./plan.ts";

const MOST_BYTES = 4096;
/** A break of a line, or a letter nobody can type. */
// eslint-disable-next-line no-control-regex -- these are what it looks for
const HIDDEN = /[\u0000-\u001f\u007f-\u009f\u2028\u2029]/;

export type FieldNote = "short" | "long" | "hidden" | "lines";

/** What was typed or pasted, without the line break a copied key often ends with. Undefined: it has several lines. */
export function oneLine(text: string): string | undefined {
  const line = text.replace(/[\r\n]+$/, "");
  return /[\r\n]/.test(line) ? undefined : line;
}

/** Why a value can't be given. An empty one has no note, and can't be given either. */
export function fieldNote(field: AskedField, text: string): FieldNote | undefined {
  if (text === "") return undefined;
  if (HIDDEN.test(text)) return "hidden";
  if (text.length > MOST_BYTES || new TextEncoder().encode(text).length > MOST_BYTES) return "long";
  return field.kind !== "username" && Array.from(text).length < 4 ? "short" : undefined;
}

export const isReady = (request: SignedRequest, typed: readonly string[]): boolean =>
  isPasskey(request) || request.fields.every((field, i) => !!typed[i] && !fieldNote(field, typed[i]));
