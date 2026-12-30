// The library as one flat list of headings and rows: Starred, then a band per source when there are several,
// and inside each source the Group by choice. By date, what needs you on any source stands before all of it.
import type { LibraryCounts, LibraryItem } from "@cadenza/app-transport/api";
import { sourceHint } from "../sources/sourceWords.ts";
import { groupKey } from "./boxKeys.ts";
import { agentLabel, repoName } from "../format.ts";
import { shortAgo, shortSession } from "./wording.ts";
import type { Waits } from "./boxes.ts";
import type { GroupBy } from "./filters.ts";
import { dayTitle } from "./spots.ts";
import { buildSections, starredInOrder, type Section, type SessionBlock } from "./sections.ts";
import type { LibraryView } from "./view.ts";

/** A paired CLI, as the headings show it. */
export interface LibraryMachine {
  id: string;
  name: string;
  online: boolean;
  /** "3 h" when offline and last seen then. */
  seenAgo?: string;
}

/** One source's part of the library. */
export interface SourceLibrary {
  /** No mode until the server has said what it is. */
  source: { id: string; name: string; host: string; mode?: string };
  signedIn: boolean;
  reachable: boolean;
  /** What it shows is from an earlier run: the server has not answered yet. */
  fromKept?: boolean;
  /** How old the shown items are when the source can't be reached, e.g. "2 h". */
  staleFor?: string;
  /** The server is too old for the filter: it says so in place of rows. */
  older?: boolean;
  items: LibraryItem[];
  /** Starred rows further down than `items` goes. */
  starred?: LibraryItem[];
  counts?: LibraryCounts;
  machines: LibraryMachine[];
  /** The order the list keeps, what waits behind the New button and which boxes are open. */
  view?: LibraryView;
}

/** One line of the library list. */
export type LibraryRow =
  | { kind: "starred"; key: string }
  /** By date: "Needs you", "Today", "November 2026". */
  | { kind: "day"; key: string; title: string; need: boolean }
  | { kind: "band"; key: string; sourceId: string; name: string; hint?: string; detail: string; signedOut: boolean }
  | {
      kind: "group";
      key: string;
      sourceId: string;
      title: string;
      detail: string;
      online?: boolean;
      /** Folded by hand: nothing under it shows. */
      folded?: boolean;
      waits?: Waits;
    }
  | {
      kind: "session";
      key: string;
      sourceId: string;
      /** The agent's name ("Claude Code") and its id ("claude-code", for its badge). */
      agent: string;
      agentId: string;
      /** The repo's short name ("shop-web"), never its git URL. */
      repo: string;
      /** The session's short id ("3f2a") and its newest change ("4m"). */
      short: string;
      when: string;
      /** What the store's toggleBox, showMore and showFewer call this session. */
      box: string;
      waits?: Waits;
      /** An old session under "Older sessions": whether its rows show. */
      open?: boolean;
    }
  | { kind: "older"; key: string; sourceId: string; box: string; count: string; waits: Waits; open: boolean }
  /** Why a source shows no rows: it is too old for the filter. */
  | { kind: "newer"; key: string; sourceId: string }
  /** `all`: how many there are, when only the filter lists every one. */
  | { kind: "more"; key: string; sourceId: string; box: string; what: "rows" | "sessions"; more: number; fewer: boolean; all?: number }
  /** `said`: what the headings above it say (rowFacts). */
  | { kind: "item"; key: string; sourceId: string; item: LibraryItem; showSource: boolean; done?: boolean; said?: string };

export interface LibraryRowOptions {
  now: number;
  /** Name sources on bands and rows; defaults to "two or more sources". */
  sourceNames?: boolean;
  /** Five rows per box, then more; off (every row shows) while filtering, searching or without a view. */
  limited?: boolean;
  /** Something is typed in the search: one list per source, whatever the grouping. */
  searching?: boolean;
  /** The groups folded by hand, by the key of their row; only asked while `limited`. */
  folded?: (key: string) => boolean;
  /** Artifacts whose row always shows while `limited`, whatever is folded: the open one, and the one Show brought. */
  always?: readonly { source: string; id: string }[];
}

interface Ctx {
  lib: SourceLibrary;
  now: number;
  many: boolean;
  hint?: string;
  out: LibraryRow[];
  opts: LibraryRowOptions;
  /** The rows of this source that always show. */
  always: LibraryItem[];
}

function itemRow(c: Ctx, item: LibraryItem, prefix = ""): LibraryRow {
  const sourceId = c.lib.source.id;
  const done = c.lib.view?.done.includes(item.id);
  const key = `${prefix}${sourceId}/${item.id}`;
  return { kind: "item", key, sourceId, item, showSource: c.many && prefix !== "", ...(done && { done }) };
}

/**
 * The text beside a source's name.
 * @internal Exported for its tests.
 */
export function bandDetail(lib: SourceLibrary): string {
  const { mode, name } = lib.source;
  // A source named after its address says the address once: "192.168.1.5 :8790 · Public".
  const host =
    lib.source.host === name ? "" : lib.source.host.startsWith(`${name}:`) ? lib.source.host.slice(name.length) : lib.source.host;
  const at = (...parts: (string | undefined)[]) => [host, ...parts].filter(Boolean).join(" · ");
  if (!lib.signedIn) return at("Signed out");
  if (!lib.reachable) {
    const age = lib.staleFor === "now" ? "a moment" : lib.staleFor;
    return at("can't reach it", age ? `last updated ${age} ago` : "showing what was saved");
  }
  const total = lib.counts?.total ?? lib.items.length;
  const need = lib.counts?.needs_you ?? lib.items.filter((i) => i.needs_you).length;
  if (need) return at(mode, `${need} need${need === 1 ? "s" : ""} you`);
  return total ? at(mode) : at(mode, "nothing yet");
}

function pushMore(
  c: Ctx,
  base: string,
  box: string,
  what: "rows" | "sessions",
  part: { more: number; fewer: boolean; all?: number },
): void {
  const { more, fewer, all } = part;
  if (!more && !fewer && !all) return;
  c.out.push({ kind: "more", key: `${base}/more:${box}`, sourceId: c.lib.source.id, box, what, more, fewer, ...(all && { all }) });
}

/** A session's heading, its rows, and what opens more of them. */
function pushBlock(c: Ctx, b: SessionBlock, base: string): void {
  if (b.head) {
    const { sessionId, agent, repo, at } = b.head;
    c.out.push({
      kind: "session",
      key: `${base}/${b.key}`,
      sourceId: c.lib.source.id,
      agent: agentLabel(agent),
      agentId: agent,
      repo: repo ? repoName(repo) : "",
      short: shortSession(sessionId),
      when: shortAgo(at, c.now),
      box: b.key,
      ...(b.waits && { waits: b.waits }),
      ...(b.old && { open: !!b.open }),
    });
  }
  if (b.old && !b.open) return;
  for (const i of [...b.items, ...(b.pins ?? [])]) c.out.push(itemRow(c, i));
  pushMore(c, base, b.key, "rows", b);
}

/** A CLI's name and "online · 3 sessions". */
function machineWords(c: Ctx, sec: Section): { title: string; detail: string; online: boolean } {
  const m = c.lib.machines.find((x) => x.id === sec.key.slice(2));
  const seen = m?.seenAgo ? `seen ${m.seenAgo === "now" ? "a moment" : m.seenAgo} ago` : "";
  // Without the server nobody knows whether it is offline, only when it was last seen.
  const away = c.lib.reachable && seen ? `offline · ${seen}` : seen || "offline";
  return {
    title: m?.name ?? sec.title,
    detail: [m?.online ? "online" : away, sec.note].filter(Boolean).join(" · "),
    online: m?.online ?? false,
  };
}

function pushSection(c: Ctx, sec: Section, groupBy: GroupBy): void {
  const sourceId = c.lib.source.id;
  const base = `${sourceId}/${groupBy === "author" ? "a:" : ""}${sec.key}`;
  const folded = !!c.opts.limited && !!c.opts.folded?.(base);
  if (sec.title) {
    const words = sec.key.startsWith("m:") ? machineWords(c, sec) : { title: sec.title, detail: groupBy === "author" ? "" : sec.note };
    c.out.push({ kind: "group", key: base, sourceId, ...words, ...(folded && { folded }), ...(sec.waits && { waits: sec.waits }) });
  }
  if (!folded) pushBlocks(c, sec, base);
}

function pushBlocks(c: Ctx, sec: Section, base: string): void {
  const sourceId = c.lib.source.id;
  for (const b of sec.blocks) pushBlock(c, b, base);
  const { older } = sec;
  if (!older) return;
  const { key: box, count, waits, open } = older;
  c.out.push({ kind: "older", key: `${base}/${box}`, sourceId, box, count, waits, open });
  if (!open) return;
  for (const b of older.blocks) pushBlock(c, b, base);
  pushMore(c, base, box, "sessions", older);
}

/** Shows the rows of a group that always show and aren't among its rows (from `start`): under the heading nearest to them. */
function addAlways(c: Ctx, sec: Section, groupBy: GroupBy, start: number): void {
  for (const item of c.always) {
    if (groupKey(item, groupBy) !== sec.key || c.out.some((r, n) => n >= start && r.kind === "item" && r.item.id === item.id)) continue;
    const session = `s:${item.session_id}`;
    let at = c.out.findIndex((r, n) => n >= start && r.kind === "session" && r.box === session);
    if (at < 0 && c.lib.view?.old.includes(item.session_id ?? "")) at = c.out.findIndex((r, n) => n >= start && r.kind === "older");
    if (at < 0) at = start;
    do at++;
    while (c.out[at]?.kind === "item");
    c.out.splice(at, 0, itemRow(c, item));
  }
}

/** The artifacts of `always` that this source has, starred ones aside: those show under Starred. */
function alwaysOf(lib: SourceLibrary, opts: LibraryRowOptions): LibraryItem[] {
  if (!opts.limited || !opts.always) return [];
  const { waiting = [], open } = lib.view ?? {};
  const rows = [...lib.items, ...waiting, ...(open ? [open] : [])];
  const ids = new Set(opts.always.flatMap((a) => (a.source === lib.source.id ? a.id : [])));
  return [...ids].flatMap((id) => rows.find((i) => i.id === id && !i.starred) ?? []);
}

function starredOf(lib: SourceLibrary): LibraryItem[] {
  return starredInOrder(lib.items, lib.starred, lib.view);
}

/** The library by date: needs you and Starred from every source, then the days of each. */
function dateRows(all: readonly Ctx[]): void {
  const lists = all.map((c) => {
    const { view } = c.lib;
    return c.lib.signedIn && view ? buildSections(c.lib.items, "date", { view, boxes: true, now: c.now, always: c.always }) : [];
  });
  const out = all[0]?.out;
  const put = (c: Ctx, sec: Section, prefix = "") => {
    for (const b of sec.blocks) {
      for (const i of [...b.items, ...(b.pins ?? [])]) c.out.push(itemRow(c, i, prefix));
      pushMore(c, c.lib.source.id, b.key, "rows", b);
    }
  };
  for (const key of ["d:need", "starred"]) {
    const parts = lists.map((l) => l.find((s) => s.key === key));
    if (!parts.some(Boolean)) continue;
    out?.push(key === "starred" ? { kind: "starred", key } : { kind: "day", key, title: dayTitle(key), need: true });
    all.forEach((c, n) => parts[n] && put(c, parts[n], key === "starred" ? "star/" : "need/"));
  }
  all.forEach((c, n) => {
    pushBand(c);
    for (const sec of lists[n] ?? []) {
      if (sec.key === "d:need" || sec.key === "starred") continue;
      c.out.push({ kind: "day", key: `${c.lib.source.id}/${sec.key}`, title: sec.title, need: false });
      put(c, sec);
    }
  });
}

function pushBand({ lib, many, out, hint }: Ctx): void {
  if (!many) return;
  const { id, name } = lib.source;
  out.push({
    kind: "band",
    key: `band/${id}`,
    sourceId: id,
    name,
    ...(hint && { hint }),
    detail: bandDetail(lib),
    signedOut: !lib.signedIn,
  });
}

/** Gives each row what the headings above it say. */
function withSaid(rows: LibraryRow[]): LibraryRow[] {
  let group = "";
  let said = "";
  return rows.map((r) => {
    if (r.kind === "item") return said ? { ...r, said } : r;
    if (r.kind === "session") said = [group, r.repo].filter(Boolean).join("\n");
    else if (r.kind !== "more")
      said = group = r.kind === "group" ? r.title : r.kind === "starred" ? "Starred" : r.kind === "older" ? group : "";
    return r;
  });
}

export function libraryRows(libs: SourceLibrary[], groupBy: GroupBy, opts: LibraryRowOptions): LibraryRow[] {
  return withSaid(rowsOf(libs, groupBy, opts));
}

function rowsOf(libs: SourceLibrary[], groupBy: GroupBy, opts: LibraryRowOptions): LibraryRow[] {
  const many = opts.sourceNames ?? libs.length >= 2;
  const out: LibraryRow[] = [];
  const names = libs.map((l) => l.source);
  const ctx = (lib: SourceLibrary): Ctx => ({
    lib,
    hint: many ? sourceHint(names, lib.source) : undefined,
    now: opts.now,
    many,
    out,
    opts,
    always: alwaysOf(lib, opts),
  });
  // In a search or filter the star stays beside its row, whatever the grouping.
  const found = opts.limited === false;
  const sectionsOf = (lib: SourceLibrary, items: LibraryItem[]) =>
    buildSections(items, groupBy, {
      counts: lib.counts,
      inlineStars: found,
      beyond: lib.starred,
      view: lib.view,
      boxes: opts.limited && !!lib.view,
    });
  if (groupBy === "date" && opts.limited && libs.every((l) => l.view || !l.signedIn)) {
    dateRows(libs.map(ctx));
    return out;
  }
  const flat = !!opts.searching || groupBy === "none" || groupBy === "date";
  // Starred stands above every source, also in the one flat list.
  const stars = libs.map((lib) => (lib.signedIn && !found ? starredOf(lib) : []));
  if (stars.some((rows) => rows.length)) {
    out.push({ kind: "starred", key: "starred" });
    libs.forEach((lib, n) => stars[n]?.forEach((i) => out.push(itemRow(ctx(lib), i, "star/"))));
  }
  for (const lib of libs) {
    const c = ctx(lib);
    pushBand(c);
    if (!lib.signedIn) continue;
    if (lib.older) out.push({ kind: "newer", key: `newer/${lib.source.id}`, sourceId: lib.source.id });
    const items = [...lib.items, ...c.always.filter((i) => !lib.items.includes(i))];
    if (flat) for (const i of items.filter((x) => found || !x.starred)) out.push(itemRow(c, i));
    else
      for (const sec of sectionsOf(lib, items)) {
        if (sec.key === "starred") continue;
        const start = out.length;
        pushSection(c, sec, groupBy);
        addAlways(c, sec, groupBy, start);
      }
  }
  return out;
}
