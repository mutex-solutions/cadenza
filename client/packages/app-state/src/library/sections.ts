import type { LibraryCounts, LibraryItem } from "@cadenza/app-transport/api";
import type { GroupBy } from "./filters.ts";

/** One agent session inside a machine's section, or a plain run of rows (no head). */
export interface SessionBlock {
  key: string;
  /** Shown above the rows when the block is one agent session. */
  head?: { sessionId: string; agent: string; repo: string; at: number };
  items: LibraryItem[];
}

/** A heading and what sits under it: Starred, Yours, a machine, Agents, Shared with you, or the one flat list. */
export interface Section {
  key: string;
  /** "starred", "yours", "agents", "shared", "m:<machine id>", or "all" for one flat list. */
  kind: string;
  /** The heading; empty for the one flat list. */
  title: string;
  /** Words after the heading, e.g. "canvases and uploads you added", "3 sessions". */
  note: string;
  blocks: SessionBlock[];
}

const TITLES: Record<string, string> = { yours: "Yours", agents: "From agents", shared: "Shared with you" };
const NOTES: Record<string, string> = { yours: "canvases and uploads you added" };

function plural(n: number, one: string, many: string): string {
  return `${n} ${n === 1 ? one : many}`;
}

/** Splits a machine's rows into one block per agent session, in the order they first appear (newest first). */
function bySession(items: LibraryItem[]): SessionBlock[] {
  const blocks = new Map<string, SessionBlock>();
  for (const it of items) {
    const sid = it.session_id ?? "";
    let b = blocks.get(sid);
    if (!b) {
      b = { key: `s:${sid}`, items: [] };
      if (sid) b.head = { sessionId: sid, agent: it.agent, repo: it.repo ?? "", at: it.updated_at };
      blocks.set(sid, b);
    }
    b.items.push(it);
  }
  return [...blocks.values()];
}

function groupKey(it: LibraryItem, by: GroupBy): string {
  return by === "author" ? it.groups.author : it.groups.machine;
}

/** The order of group keys: the server's fixed order from the counts, then any key it didn't list. */
function order(keys: Iterable<string>, counts: LibraryCounts | undefined, by: GroupBy): string[] {
  const known = (by === "author" ? counts?.authors : counts?.machines)?.map((g) => g.key) ?? [];
  const seen = new Set(keys);
  return [...known.filter((k) => seen.has(k)), ...[...seen].filter((k) => !known.includes(k))];
}

function machineName(key: string, items: LibraryItem[], counts: LibraryCounts | undefined): string {
  return counts?.machines.find((g) => g.key === key)?.name || items[0]?.machine || key.slice(2);
}

function groupSection(key: string, items: LibraryItem[], by: GroupBy, counts: LibraryCounts | undefined): Section {
  if (by === "machine" && key.startsWith("m:")) {
    const blocks = bySession(items);
    const sessions = blocks.filter((b) => b.head).length;
    return { key, kind: key, title: machineName(key, items, counts), note: plural(sessions, "session", "sessions"), blocks };
  }
  return { key, kind: key, title: TITLES[key] ?? key, note: NOTES[key] ?? "", blocks: [{ key: `${key}:rows`, items }] };
}

/**
 * The library as headings and rows (R86, R87). Starred artifacts sit in
 * Starred at the top; the rest follow Group by. While searching, results
 * are one list, best match first as the server sent them.
 */
export function buildSections(items: LibraryItem[], by: GroupBy, counts?: LibraryCounts, searching = false): Section[] {
  if (searching || by === "none")
    return items.length ? [{ key: "all", kind: "all", title: "", note: "", blocks: [{ key: "all", items }] }] : [];
  const starred = items.filter((i) => i.starred);
  const rest = items.filter((i) => !i.starred);
  const out: Section[] = [];
  if (starred.length)
    out.push({ key: "starred", kind: "starred", title: "Starred", note: "", blocks: [{ key: "starred", items: starred }] });
  const groups = new Map<string, LibraryItem[]>();
  for (const it of rest) {
    const k = groupKey(it, by);
    const list = groups.get(k);
    if (list) list.push(it);
    else groups.set(k, [it]);
  }
  for (const k of order(groups.keys(), counts, by)) out.push(groupSection(k, groups.get(k) ?? [], by, counts));
  return out;
}

/** The rows in the order they show, for moving through them with the keyboard. */
export function rowOrder(sections: Section[]): LibraryItem[] {
  return sections.flatMap((s) => s.blocks.flatMap((b) => b.items));
}
