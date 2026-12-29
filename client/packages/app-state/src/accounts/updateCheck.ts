// What the web app says of the daily update check, and when it looks again.

import { serverNow } from "@cadenza/app-transport";
import type { UpdateCheck } from "@cadenza/app-transport/api";
import { timeAgo } from "../format.ts";
import { momentText } from "../exactFormat.ts";

/** Why there is no switch, per state the server's environment or build sets. */
const FIXED: Record<string, string> = {
  env_off: "Off, set by the server's environment (CADENZA_UPDATE_CHECK or DO_NOT_TRACK).",
  log: "An example of the request goes to the server's log when it starts, and nothing is sent (CADENZA_UPDATE_CHECK=log).",
  no_key: "This build can't check for updates. Only official releases can.",
};

/** The question to an admin where the check is off until somebody says yes: all that the request holds, in short. */
const ASK =
  "Once a day this server asks the Cadenza project for the newest version. It sends a random id, its own version, how it was " +
  "installed and its mode, and nothing about you. The project counts servers by it. Nothing is sent until you say yes.";

/** That a newer version is out, if one is. */
export function updateCheckNews(c: UpdateCheck): string | undefined {
  return c.new_version && `Version ${c.new_version} is out`;
}

/** Whether an admin can switch the check here. */
export function updateCheckFixed(c: UpdateCheck): boolean {
  return c.state in FIXED;
}

/** The line under the switch: why there is none, when the first request leaves, or what came of the last try. */
export function updateCheckText(c: UpdateCheck, now: number = serverNow()): string {
  const fixed = FIXED[c.state];
  if (fixed) return fixed;
  if (c.state === "ask") return ASK;
  if (c.first_at) {
    const when = c.first_at > now ? `on ${momentText(c.first_at)} at the earliest, after a day of running` : "within minutes";
    return `Starts ${when}.${c.last_at ? "" : " Nothing has been sent yet."}`;
  }
  if (!c.last_at)
    return c.state === "on" ? "Starts after the server has run for a day. Nothing has been sent yet." : "Nothing has been sent.";
  const result = !c.last_result ? "no answer" : c.last_result === "ok" ? "answered" : `no version (${c.last_result})`;
  return `Last try: ${timeAgo(c.last_at, now)} · ${isWaiting(c, now) ? "waiting for the answer" : result}`;
}

/** What the menu's Admin item says: a newer version, or once that the check is about to begin or needs an answer. */
export function updateCheckHint(c: UpdateCheck | null, told: boolean): string | undefined {
  const news = c && updateCheckNews(c);
  if (news) return news;
  if (told) return undefined;
  if (c?.state === "ask") return "Check for updates?";
  return c?.state === "on" && c.first_at ? "Update check starts soon" : undefined;
}

const MINUTE = 60_000;

/** A request takes ten seconds at most, so one without an answer after a minute has none. */
function isWaiting(c: UpdateCheck, now: number): boolean {
  return !!c.last_at && !c.last_result && Math.abs(now - c.last_at) < MINUTE;
}

/** How long what c says stays true, in milliseconds; undefined when only an admin or a later day changes it. */
export function updateCheckStaleIn(c: UpdateCheck, now: number = serverNow()): number | undefined {
  if (c.state !== "on") return undefined;
  if (isWaiting(c, now)) return 5000;
  // Once it is due, the server sends it within its next ten minutes. A timer can't wait for more than 24 days.
  if (c.first_at) return Math.min(Math.max(c.first_at - now, MINUTE), 24 * 60 * MINUTE);
  return undefined;
}
