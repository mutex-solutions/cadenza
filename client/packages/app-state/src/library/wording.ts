import type { LibraryCounts, LibraryItem } from "@cadenza/app-transport/api";
import { ALSO_OPTIONS, WHO_OPTIONS, type LibraryFilters } from "./filters.ts";
import { isOwn, rowKind, rowLine, rowNeed, rowVerdict, type RowItem } from "./rowkind.ts";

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
export function rowLabel(it: RowItem, agentInHeading: boolean, now: number = Date.now()): string {
  const place = agentInHeading ? "" : isOwn(it) ? "" : it.machine;
  return [it.title, rowLine(it), rowNeed(it)?.text ?? rowVerdict(it), place, spokenAgo(it.updated_at, now)].filter(Boolean).join(", ");
}

/** One filter in the result line, with the key that removes it. */
export interface FilterTag {
  key: "need" | "star" | "who" | "machine" | "session" | `also:${string}`;
  label: string;
}

/** The filters in force, as tags for the result line ("· Needs you ×"). */
export function filterTags(f: LibraryFilters, machineName: (id: string) => string): FilterTag[] {
  const tags: FilterTag[] = [];
  if (f.star) tags.push({ key: "star", label: "Starred" });
  if (f.need) tags.push({ key: "need", label: "Needs you" });
  if (f.who !== "all") tags.push({ key: "who", label: WHO_OPTIONS.find((w) => w.id === f.who)?.label ?? f.who });
  if (f.machine) tags.push({ key: "machine", label: machineName(f.machine) });
  if (f.session) tags.push({ key: "session", label: "One session" });
  for (const a of f.also) tags.push({ key: `also:${a}`, label: ALSO_OPTIONS.find((o) => o.id === a)?.label ?? a });
  return tags;
}

/** The filters without the one a tag stands for. */
export function removeTag(f: LibraryFilters, key: FilterTag["key"]): LibraryFilters {
  if (key === "star") return { ...f, star: false };
  if (key === "need") return { ...f, need: false };
  if (key === "who") return { ...f, who: "all" };
  if (key === "machine") return { ...f, machine: "" };
  if (key === "session") return { ...f, session: "" };
  return { ...f, also: f.also.filter((a) => `also:${a}` !== key) };
}

/** The count part of the result line: `2 of 12`, `3 of 12 match "check"`. */
export function resultCount(counts: Pick<LibraryCounts, "matching" | "total">, q: string): string {
  const text = q.trim();
  return `${counts.matching} of ${counts.total}${text ? ` match “${text}”` : ""}`;
}

/** What an empty list says while filtering: "Nothing starred from agents on vm0 needs you". */
export function emptyText(f: LibraryFilters, machineName: (id: string) => string): string {
  if (f.q.trim()) return `Nothing matches “${f.q.trim()}”`;
  const who = { all: "", yours: "of yours", agents: "from agents", shared: "shared with you" }[f.who];
  const also = f.also.map(
    (a) => ({ public: "public", readable: "readable by other agents", approved: "approved", archived: "archived" })[a],
  );
  let t = ["Nothing", f.star ? "starred" : "", also.join(", "), who].filter(Boolean).join(" ");
  if (f.machine) t += ` on ${machineName(f.machine)}`;
  if (f.need) t += " needs you";
  return t;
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
