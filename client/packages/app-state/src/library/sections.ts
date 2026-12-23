import type { LibraryCounts, LibraryItem } from "@cadenza/app-transport/api";
import type { GroupBy } from "./filters.ts";
import { starredRows } from "./starred.ts";

/** One agent session inside a CLI's section, or a plain run of rows (no head). */
export interface SessionBlock {
  key: string;
  /** Shown above the rows when the block is one agent session. */
  head?: { sessionId: string; agent: string; repo: string; at: number };
  items: LibraryItem[];
}

/** A heading and what sits under it: Starred, Yours, a client, Agents, Shared with you, or the one flat list. */
export interface Section {
  key: string;
  /** "starred", "yours", "agents", "shared", "c:<phone or browser name>", "m:<CLI id>", or "all" for one flat list. */
  kind: string;
  /** The heading; empty for the one flat list. */
  title: string;
  /** Words after the heading, e.g. "canvases and uploads you added", "3 sessions". */
  note: string;
  blocks: SessionBlock[];
}

const TITLES: Record<string, string> = { yours: "Yours", agents: "From agents", shared: "Shared with you" };
const NOTES: Record<string, string> = { yours: "canvases and uploads you added" };
/** After a phone's or browser's name. */
const CLIENT_NOTE = "what you added there";

function plural(n: number, one: string, many: string): string {
  return `${n} ${n === 1 ? one : many}`;
}

/** Splits a CLI's rows into one block per agent session, in the order they first appear (newest first). */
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
  return by === "author" ? it.groups.author : it.groups.client;
}

/** Where a group sits: Yours, your phones and browsers, CLIs or agents, then what others shared. */
function rank(key: string): number {
  if (key === "yours") return 0;
  if (key.startsWith("c:")) return 1;
  return key === "shared" ? 3 : 2;
}

/** The order of group keys: the server's fixed order from the counts, then any key it didn't list. */
function order(keys: Iterable<string>, counts: LibraryCounts | undefined, by: GroupBy): string[] {
  const known = (by === "author" ? counts?.authors : counts?.clients)?.map((g) => g.key) ?? [];
  const seen = new Set(keys);
  const all = [...known.filter((k) => seen.has(k)), ...[...seen].filter((k) => !known.includes(k))];
  // Phones and browsers go by name, as the server orders them; the rest keep the order above.
  return all.sort((a, b) => rank(a) - rank(b) || (rank(a) === 1 ? (a < b ? -1 : a > b ? 1 : 0) : 0));
}

/** A client's name: a CLI's from its machine, a phone's or browser's as Settings → Clients shows it. */
function clientName(key: string, items: LibraryItem[], counts: LibraryCounts | undefined): string {
  const own = key.startsWith("m:") ? items[0]?.machine : items[0]?.client_name;
  return counts?.clients.find((g) => g.key === key)?.name || own || key.slice(2);
}

function groupSection(key: string, items: LibraryItem[], by: GroupBy, counts: LibraryCounts | undefined): Section {
  if (by === "client" && key.startsWith("m:")) {
    const blocks = bySession(items);
    const sessions = blocks.filter((b) => b.head).length;
    return { key, kind: key, title: clientName(key, items, counts), note: plural(sessions, "session", "sessions"), blocks };
  }
  const blocks = items.length ? [{ key: `${key}:rows`, items }] : [];
  if (by === "client" && key.startsWith("c:")) return { key, kind: key, title: clientName(key, items, counts), note: CLIENT_NOTE, blocks };
  return { key, kind: key, title: TITLES[key] ?? key, note: NOTES[key] ?? "", blocks };
}

/**
 * The library as headings and rows; while searching, one list in the server's best-match order.
 * Each key in `also` gets its heading even with no rows (the web app lists drafts under it); `beyond` are starred rows
 * further down than `items` goes.
 */
export function buildSections(
  items: LibraryItem[],
  by: GroupBy,
  counts?: LibraryCounts,
  searching = false,
  also: readonly string[] = [],
  beyond: LibraryItem[] = [],
): Section[] {
  if (searching || by === "none")
    return items.length ? [{ key: "all", kind: "all", title: "", note: "", blocks: [{ key: "all", items }] }] : [];
  const starred = starredRows(items, beyond);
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
  for (const k of also) if (!groups.has(k)) groups.set(k, []);
  for (const k of order(groups.keys(), counts, by)) out.push(groupSection(k, groups.get(k) ?? [], by, counts));
  return out;
}

/** The rows in the order they show, for moving through them with the keyboard. */
export function rowOrder(sections: Section[]): LibraryItem[] {
  return sections.flatMap((s) => s.blocks.flatMap((b) => b.items));
}
