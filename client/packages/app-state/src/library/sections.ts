import type { LibraryCounts, LibraryItem } from "@cadenza/app-transport/api";
import { boxKey, groupKey, olderKey } from "./boxKeys.ts";
import { addWaits, boxPart, boxTotal, boxWaits, countRows, groupWaits, type BoxPart, type Waits } from "./boxes.ts";
import { daySections } from "./days.ts";
import type { GroupBy } from "./filters.ts";
import { starredRows } from "./starred.ts";
import type { LibraryView } from "./view.ts";

/** One agent session inside a CLI's section, or a plain run of rows (no head). */
export interface SessionBlock {
  key: string;
  /** Shown above the rows when the block is one agent session. */
  head?: { sessionId: string; agent: string; repo: string; at: number };
  /** The rows to show: five, then more. */
  items: LibraryItem[];
  /** Everything in the block; undefined where nothing is folded. */
  waits?: Waits;
  /** Rows that always show and aren't among `items`: they stand below them, also when the block is folded. */
  pins?: LibraryItem[];
  /** Rows "Show 5 more" adds, and whether it can close again. */
  more: number;
  fewer: boolean;
  /** How many there are in all, at the end of rows that aren't all of them: the filter lists the rest. */
  all?: number;
  /** An old session: folded until you open it. */
  old?: boolean;
  open?: boolean;
}

/** A CLI's old sessions, under one line. */
export interface OlderSessions extends Omit<BoxPart<SessionBlock>, "shown"> {
  key: string;
  open: boolean;
  /** How many: "9", or "9+" while the library has more pages. */
  count: string;
  waits: Waits;
  blocks: SessionBlock[];
  /** Rows that always show, of the sessions that don't. */
  pins: LibraryItem[];
}

/** A heading and what sits under it: Starred, Yours, a client, Agents, Shared with you, or the one flat list. */
export interface Section {
  key: string;
  /** "starred", "yours", "agents", "shared", "c:<phone or browser name>", "m:<CLI id>", "d:<day or month>", or "all" for one flat list. */
  kind: string;
  /** The heading; empty for the one flat list. */
  title: string;
  /** Words after the heading, e.g. "notes and uploads you added", "3 sessions". */
  note: string;
  /** Everything under the heading; undefined where nothing is folded. */
  waits?: Waits;
  blocks: SessionBlock[];
  older?: OlderSessions;
  /** Its rows that always show, for when you folded the whole group. */
  pins?: LibraryItem[];
}

export interface SectionOptions {
  counts?: LibraryCounts;
  /** One list, in the server's order. */
  searching?: boolean;
  /** Groups that get their heading even with no rows (the web app lists drafts under it). */
  also?: readonly string[];
  /** Keep stars in their groups instead of pulling them into a separate section. */
  inlineStars?: boolean;
  /** Starred rows further down than the items go. */
  beyond?: LibraryItem[];
  /** The order the list keeps; without it, the order the rows are in. */
  view?: LibraryView;
  /** Rows that show whatever is folded or not loaded: the open artifact, and the one Show brought. */
  always?: LibraryItem[];
  /** Five rows per box, and old sessions under one line; needs the view. */
  boxes?: boolean;
  /** By date: the time the headings go by. */
  now?: number;
}

const TITLES: Record<string, string> = { yours: "Yours", agents: "From agents", shared: "Shared with you" };
const NOTES: Record<string, string> = { yours: "notes and uploads you added" };
/** After a phone's or browser's name. */
const CLIENT_NOTE = "what you added there";

function plural(n: number, one: string, many: string): string {
  return `${n} ${n === 1 ? one : many}`;
}

const pinned = (items: LibraryItem[], o: SectionOptions) => items.filter((i) => o.always?.includes(i));

/** What shows below a box's first rows: what always shows, and what needs you. `counted`: how many the box's total has. */
function pinsOf(key: string, items: LibraryItem[], shown: LibraryItem[], by: GroupBy, v: LibraryView, o: SectionOptions) {
  const have = new Set(items.map((i) => i.id));
  const below = v.needing.filter((i) => i.needs_you && !i.starred && !have.has(i.id) && boxKey(i, by) === key);
  const pins = [...items.filter((i) => !shown.includes(i) && (o.always?.includes(i) || v.asked.includes(i.id))), ...below];
  const counts = (i: LibraryItem) => !v.waiting.some((w) => w.id === i.id) && (!!v.next || !below.includes(i));
  return { pins, counted: pins.filter(counts).length };
}

/** A block with its first rows, or all of them where nothing folds. */
function block(key: string, items: LibraryItem[], by: GroupBy, o: SectionOptions, head?: SessionBlock["head"]): SessionBlock {
  const v = o.boxes ? o.view : undefined;
  if (!v) return { key, items, more: 0, fewer: false, ...(head && { head }) };
  const old = !!head && v.old.includes(head.sessionId);
  const opened = v.opened[key] ?? (old ? 0 : undefined);
  const total = boxTotal(v, key, by);
  const { shown, more, fewer } = boxPart(items, opened, total);
  const waits = boxWaits(v, key, by);
  const { pins, counted } = pinsOf(key, items, shown, by, v, o);
  const left = Math.max(0, Math.max(items.length, total) - shown.length - counted);
  return {
    key,
    items: shown,
    pins,
    more: Math.min(more, left),
    fewer,
    waits,
    ...(head && { head }),
    ...(old && { old, open: opened !== 0 }),
  };
}

/** Splits a CLI's rows into one block per agent session, in the order the list keeps, else as they first appear. */
function bySession(group: string, items: LibraryItem[], o: SectionOptions): SessionBlock[] {
  const sessions = new Map<string, LibraryItem[]>();
  for (const it of items) {
    const sid = it.session_id ?? "";
    const rows = sessions.get(sid);
    if (rows) rows.push(it);
    else sessions.set(sid, [it]);
  }
  const places = o.view?.places ?? [];
  const at = (sid: string) => (places.includes(sid) ? places.indexOf(sid) : places.length);
  return [...sessions]
    .sort((a, b) => at(a[0]) - at(b[0]))
    .map(([sid, rows]) => {
      const [it] = rows;
      if (!sid || !it) return block(group, rows, "client", o);
      const newest = Math.max(...rows.map((r) => r.updated_at));
      return block(`s:${sid}`, rows, "client", o, { sessionId: sid, agent: it.agent, repo: it.repo ?? "", at: newest });
    });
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

/** A client's name: a CLI's from its machine, a phone's or browser's as Settings → Devices shows it. */
function clientName(key: string, items: LibraryItem[], counts: LibraryCounts | undefined): string {
  const own = key.startsWith("m:") ? items[0]?.machine : items[0]?.client_name;
  return counts?.clients.find((g) => g.key === key)?.name || own || key.slice(2);
}

/** A CLI's old sessions as one line: five sessions once open, then more. */
function olderSessions(group: string, blocks: SessionBlock[], v: LibraryView, o: SectionOptions): OlderSessions {
  const key = olderKey(group);
  const opened = v.opened[key] ?? 0;
  const { shown, ...part } = boxPart(blocks, opened);
  const hidden = blocks.slice(shown.length).flatMap((b) => [...b.items, ...(b.pins ?? [])]);
  const pins = pinned(hidden, o);
  const waits = addWaits(blocks.map((b) => b.waits ?? countRows(b.items)));
  return { key, open: opened > 0, count: `${blocks.length}${v.next ? "+" : ""}`, waits, blocks: shown, pins, ...part };
}

function machineSection(key: string, items: LibraryItem[], o: SectionOptions): Section {
  const all = bySession(key, items, o);
  // While the library has more pages, nobody knows how many there are.
  const note = o.view?.next ? "" : plural(all.filter((b) => b.head).length, "session", "sessions");
  const sec: Section = { key, kind: key, title: clientName(key, items, o.counts), note, blocks: all };
  if (!o.boxes || !o.view) return sec;
  const old = all.filter((b) => b.old);
  // Its sessions say how much is unread, its own count what needs you, also further down than the pages go.
  const counted = addWaits(all.flatMap((b) => b.waits ?? []));
  sec.waits = groupWaits(o.view, key, "client", counted);
  sec.blocks = all.filter((b) => !b.old);
  if (old.length) sec.older = olderSessions(key, old, o.view, o);
  // More old sessions can follow: what is unread in those here is not what the line stands for.
  if (sec.older && counted.total < sec.waits.total) sec.older.waits.unread = 0;
  return sec;
}

function groupSection(key: string, items: LibraryItem[], by: GroupBy, o: SectionOptions): Section {
  if (by === "client" && key.startsWith("m:")) return machineSection(key, items, o);
  const blocks = items.length ? [block(key, items, by, o)] : [];
  const client = by === "client" && key.startsWith("c:");
  const title = client ? clientName(key, items, o.counts) : (TITLES[key] ?? key);
  const note = client ? CLIENT_NOTE : (NOTES[key] ?? "");
  return { key, kind: key, title, note, blocks, ...(blocks[0]?.waits && { waits: blocks[0].waits }) };
}

/** The starred rows in the order they keep; what you star now goes on top. */
export function starredInOrder(items: LibraryItem[], beyond?: LibraryItem[], view?: LibraryView): LibraryItem[] {
  const stars = view?.stars ?? [];
  return starredRows(items, beyond).sort((a, b) => stars.indexOf(a.id) - stars.indexOf(b.id));
}

function starredSection(items: LibraryItem[], o: SectionOptions): Section | undefined {
  const rows = starredInOrder(items, o.beyond, o.view);
  if (!rows.length) return undefined;
  const all = { key: "starred", items: rows, more: 0, fewer: false };
  return { key: "starred", kind: "starred", title: "Starred", note: "", blocks: [all] };
}

/** The library as headings and rows; while searching, and by date while anything narrows it, one list. */
export function buildSections(loaded: LibraryItem[], by: GroupBy, o: SectionOptions = {}): Section[] {
  const items = [...loaded, ...(o.always ?? []).filter((i) => !loaded.includes(i))];
  if (by === "date" && o.boxes && o.view) return daySections(o.view, o.now ?? Date.now(), o);
  if (o.searching || by === "none" || by === "date") {
    const all = { key: "all", items, more: 0, fewer: false };
    return items.length ? [{ key: "all", kind: "all", title: "", note: "", blocks: [all] }] : [];
  }
  const starred = o.inlineStars ? undefined : starredSection(items, o);
  const groups = new Map<string, LibraryItem[]>();
  for (const it of items) {
    if (starred && it.starred) continue;
    const k = groupKey(it, by);
    const list = groups.get(k);
    if (list) list.push(it);
    else groups.set(k, [it]);
  }
  for (const k of o.also ?? []) if (!groups.has(k)) groups.set(k, []);
  const rest = order(groups.keys(), o.counts, by).map((k) => {
    const mine = groups.get(k) ?? [];
    return { ...groupSection(k, mine, by, o), pins: pinned(mine, o) };
  });
  return starred ? [starred, ...rest] : rest;
}

/** The rows in the order they show, for moving through them with the keyboard. */
export function rowOrder(sections: Section[]): LibraryItem[] {
  const rows = (b: SessionBlock) => [...b.items, ...(b.pins ?? [])];
  return sections.flatMap((s) => [...s.blocks.flatMap(rows), ...(s.older?.blocks.flatMap(rows) ?? []), ...(s.older?.pins ?? [])]);
}
