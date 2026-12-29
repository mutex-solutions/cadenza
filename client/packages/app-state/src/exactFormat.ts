// Exact days, times and sizes, for screens that open one thing. Apart from format.ts, which the rows of the library need.
import { MONTHS } from "./format.ts";

/** A date or time that never breaks at the end of a line. */
export const unbroken = (s: string): string => s.replaceAll(" ", "\u00a0");

/** A day nobody can take for another, e.g. "5 Jan 2027": the server's own day (UTC), as its emails and messages write it. */
export function dayText(ms: number, now?: number): string {
  const d = new Date(ms);
  const day = `${d.getUTCDate()} ${MONTHS[d.getUTCMonth()]}`;
  return now !== undefined && d.getUTCFullYear() === new Date(now).getUTCFullYear() ? day : `${day} ${d.getUTCFullYear()}`;
}

/** The day something was made, on this device's clock: "5 Jan", with the year when it is not this one. */
export function madeDay(ms: number, now: number): string {
  const d = new Date(ms);
  const day = `${d.getDate()} ${MONTHS[d.getMonth()]}`;
  return d.getFullYear() === new Date(now).getFullYear() ? day : `${day} ${d.getFullYear()}`;
}

/** A moment on this device's clock, e.g. "5 Jan 2027, 09:05". */
export function momentText(ms: number): string {
  const d = new Date(ms);
  const two = (n: number) => String(n).padStart(2, "0");
  return `${d.getDate()} ${MONTHS[d.getMonth()]} ${d.getFullYear()}, ${two(d.getHours())}:${two(d.getMinutes())}`;
}

/** Video time as m:ss. */
export function clock(ms: number): string {
  const total = Math.max(0, Math.floor(ms / 1000));
  return `${Math.floor(total / 60)}:${String(total % 60).padStart(2, "0")}`;
}

/**
 * How a post is named in pickers: "Version 2 · Layout"; a title that already says "Version 2" is used as is.
 * @internal Exported for its tests.
 */
export function postLabel(seq: number, title: string): string {
  const t = title.trim();
  if (/^(round|version)\b/i.test(t)) return t;
  return t ? `Version ${seq} · ${t}` : `Version ${seq}`;
}

/** A code as a screen reader should say it: character by character, with a pause between its groups. */
export const spellCode = (code: string): string =>
  code
    .split(/[\s-]+/)
    .map((group) => [...group].join(" "))
    .join(", ");
