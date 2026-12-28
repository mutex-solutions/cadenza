import { monthDay } from "../format.ts";

const MINUTE = 60_000;
const HOUR = 60 * MINUTE;
const DAY = 24 * HOUR;

/** Compact time on rows: "now", "4m", "2h", "3d", then "Dec 9", "Nov 23, 2025". */
export function shortAgo(ms: number, now: number = Date.now()): string {
  const d = Math.max(0, now - ms);
  if (d < MINUTE) return "now";
  if (d < HOUR) return `${Math.floor(d / MINUTE)}m`;
  if (d < DAY) return `${Math.floor(d / HOUR)}h`;
  if (d < 7 * DAY) return `${Math.floor(d / DAY)}d`;
  return monthDay(ms, "short", now);
}

/**
 * The same time for screen readers: "just now", "4 minutes ago".
 * @internal Exported for its tests.
 */
export function spokenAgo(ms: number, now: number = Date.now()): string {
  const d = Math.max(0, now - ms);
  const say = (n: number, unit: string) => `${n} ${unit}${n === 1 ? "" : "s"} ago`;
  if (d < MINUTE) return "just now";
  if (d < HOUR) return say(Math.floor(d / MINUTE), "minute");
  if (d < DAY) return say(Math.floor(d / HOUR), "hour");
  if (d < 7 * DAY) return say(Math.floor(d / DAY), "day");
  return monthDay(ms, "long", now);
}

/** A session's short name in its heading: the first four characters of its id after any prefix. */
export function shortSession(id: string): string {
  return id.replace(/^[a-z]+_/, "").slice(0, 4);
}

/** What the library says when you are signed out of its only source. */
export function signedOutOf(source: string): string {
  return `You're signed out of ${source}.`;
}

/** The tab title: `(2) Checkout redesign · Cadenza` while two things need you. */
export function tabTitle(needsYou: number, page?: string): string {
  const label = page ? `${page} · ` : "";
  return needsYou > 0 ? `(${needsYou}) ${label}Cadenza` : `${label}Cadenza`;
}
