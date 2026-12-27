import type { LibraryItem } from "@cadenza/app-transport/api";
import { isOwn, rowKind, rowLine, rowNeed, rowVerdict, type RowItem } from "./rowkind.ts";
import { peopleLine } from "../sharing/theirRow.ts";

const MINUTE = 60_000;
const HOUR = 60 * MINUTE;
const DAY = 24 * HOUR;

/** Compact time on rows: "now", "4m", "2h", "3d", then "Dec 9". */
export function shortAgo(ms: number, now: number = Date.now()): string {
  const d = Math.max(0, now - ms);
  if (d < MINUTE) return "now";
  if (d < HOUR) return `${Math.floor(d / MINUTE)}m`;
  if (d < DAY) return `${Math.floor(d / HOUR)}h`;
  if (d < 7 * DAY) return `${Math.floor(d / DAY)}d`;
  return new Date(ms).toLocaleDateString("en", { month: "short", day: "numeric" });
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
  return new Date(ms).toLocaleDateString("en", { month: "long", day: "numeric" });
}

/** Whether the row's status describes an agent's work; your own uploads and canvases are "active" while open. */
export function agentAtWork(it: Pick<LibraryItem, "author" | "status" | "groups">): boolean {
  return !(isOwn(it) && it.status === "active");
}

/** What the artifact is, under its title: "Before & after · version 2" (see rowKind). */
export function rowWhat(it: RowItem): string {
  return rowKind(it);
}

/** How a screen reader reads a row: "title, what it is, status, place, 2 hours ago". */
export function rowLabel(it: RowItem, agentInHeading: boolean, now: number = Date.now(), what = rowLine(it)): string {
  const place = agentInHeading ? "" : isOwn(it) ? "" : it.machine;
  return [it.title, what, peopleLine(it), rowNeed(it)?.text ?? rowVerdict(it), place, spokenAgo(it.updated_at, now)]
    .filter(Boolean)
    .join(", ");
}

const INITIALS: Record<string, string> = {
  "claude-code": "CC",
  claude: "CC",
  codex: "CX",
  gemini: "GM",
  cursor: "CU",
  hermes: "HE",
  opencode: "OC",
  dsh: "DS",
};

/** The two letters on an agent's badge in a session heading: "CC", "CX". */
export function agentInitials(agent: string): string {
  return INITIALS[agent] ?? (agent.slice(0, 2).toUpperCase() || "AG");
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
