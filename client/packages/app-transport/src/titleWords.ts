import { bytes, seenLetters } from "./letters.ts";

/** The start of a text in at most limit characters as people see them, with … when there is more. */
export function shortened(text: string, limit: number): string {
  const all = text.length <= limit ? [] : seenLetters(text);
  return all.length <= limit ? text : `${all.slice(0, limit).join("").trimEnd()}…`;
}

/** Whether the server takes a title of up to limit characters: it also counts 16 bytes for each. */
export const titleFits = (title: string, limit: number): boolean => seenLetters(title).length <= limit && bytes(title) <= 16 * limit;
