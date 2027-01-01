/**
 * Numbers with more digits than a JavaScript number holds, kept as they were written. Read, such a number becomes text
 * with two characters nobody sees in front; it stays that through every store and message of the apps, and leaves for
 * the server as the number it was.
 */
const MARK = "\u2063\u2060";
const NUMBER = /^-?(?:0|[1-9]\d*)(?:\.\d+)?(?:[eE][+-]?\d+)?$/;
/** Quick, for the many answers without one: a minus zero, a power of ten, or 16 digits. */
const MAYBE = /(?:^|[[:,\s])(?:-0|-?[\d.]{16}|-?\d[\d.]*[eE])/;

function digits(text: string): string {
  const all = text.replace(/e.*/i, "").replace(/\D/g, "").replace(/^0+/, "");
  let end = all.length;
  while (all[end - 1] === "0") end--;
  return all.slice(0, end);
}

/** A number as it is typed or written in JSON: a JavaScript number when that has all of it. */
export function exactNumber(text: string): number | string {
  const n = Number(text);
  if (!NUMBER.test(text)) return n;
  return Math.abs(n) > Number.MAX_SAFE_INTEGER || Object.is(n, -0) || digits(text) !== digits(String(n)) ? MARK + text : n;
}

export const isExact = (v: unknown): v is string => typeof v === "string" && v.startsWith(MARK) && NUMBER.test(v.slice(MARK.length));

/** What people see of a value: the number as it was written. */
export const written = <T>(v: T): T | string => (isExact(v) ? v.slice(MARK.length) : v);

/** JSON.parse that keeps every digit. */
export function readJson(text: string): unknown {
  if (!MAYBE.test(text)) return JSON.parse(text);
  let out = "";
  for (let at = 0; at < text.length;) {
    const quote = text.indexOf('"', at);
    const from = quote < 0 ? text.length : quote;
    out += text.slice(at, from).replace(/-?\d[\d.eE+-]*/g, (n) => {
      const kept = exactNumber(n);
      return typeof kept === "string" ? `"${kept}"` : n;
    });
    // The text in quotes, to the quote that no backslash stands for.
    let end = from;
    for (let slashes = 1; slashes % 2;) {
      end = text.indexOf('"', end + 1);
      if (end < 0) end = text.length;
      for (slashes = 0; text[end - 1 - slashes] === "\\";) slashes++;
      if (end === text.length) break;
    }
    out += text.slice(from, end + 1);
    at = end + 1;
  }
  return JSON.parse(out);
}

/** JSON.stringify that writes them as the numbers they are. */
export function writeJson(v: unknown, space?: number): string {
  // Nothing at all has no JSON, whatever the type says.
  const text = JSON.stringify(v, null, space) as string | undefined;
  return (
    text?.includes(MARK) ? text.replace(/"\u2063\u2060([^"\\]*)"(?!\s*:)/g, (all, n: string) => (NUMBER.test(n) ? n : all)) : text
  ) as string;
}

/** Both, for the client (addEndpoints). */
export const exactJson = { parse: readJson, stringify: (v: unknown): string => writeJson(v) };
