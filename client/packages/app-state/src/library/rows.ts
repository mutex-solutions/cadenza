// The library as one flat list of headings and rows: Starred, then a band per source when there are several,
// and inside each source the Group by choice.
import type { LibraryCounts, LibraryItem } from "@cadenza/app-transport/api";
import { agentLabel, repoName } from "../format.ts";
import { shortAgo, shortSession } from "./wording.ts";
import type { GroupBy } from "./filters.ts";
import { starredRows } from "./starred.ts";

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
  source: { id: string; name: string; host: string; mode: string };
  signedIn: boolean;
  reachable: boolean;
  /** How old the shown items are when the source can't be reached, e.g. "2 h". */
  staleFor?: string;
  items: LibraryItem[];
  /** Starred rows further down than `items` goes. */
  starred?: LibraryItem[];
  counts?: LibraryCounts;
  machines: LibraryMachine[];
}

/** One line of the library list. */
export type LibraryRow =
  | { kind: "starred"; key: string }
  | { kind: "band"; key: string; sourceId: string; name: string; detail: string; signedOut: boolean }
  | { kind: "group"; key: string; sourceId: string; title: string; detail: string; online?: boolean }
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
    }
  | { kind: "item"; key: string; sourceId: string; item: LibraryItem; showSource: boolean };

export interface LibraryRowOptions {
  now: number;
  /** Name sources on bands and rows; defaults to "two or more sources". */
  sourceNames?: boolean;
}

interface Ctx {
  lib: SourceLibrary;
  now: number;
  many: boolean;
  out: LibraryRow[];
}

const plural = (n: number, one: string, many: string) => `${n} ${n === 1 ? one : many}`;

function itemRow(c: Ctx, item: LibraryItem, prefix = ""): LibraryRow {
  const sourceId = c.lib.source.id;
  return { kind: "item", key: `${prefix}${sourceId}/${item.id}`, sourceId, item, showSource: c.many && prefix !== "" };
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
  const at = (...parts: string[]) => [host, ...parts].filter(Boolean).join(" · ");
  if (!lib.signedIn) return at("Signed out");
  if (!lib.reachable) {
    const age = lib.staleFor === "now" ? "a moment" : lib.staleFor;
    return at("can't reach it", age ? `showing ${age} old` : "showing what was saved");
  }
  const total = lib.counts?.total ?? lib.items.length;
  const need = lib.counts?.needs_you ?? lib.items.filter((i) => i.needs_you).length;
  if (need) return at(mode, `${need} need${need === 1 ? "s" : ""} you`);
  return total ? at(mode) : at(mode, "nothing yet");
}

/** Items under session headings, sessions in the order first seen; items without a session stay plain. */
function pushSessions(c: Ctx, items: LibraryItem[], keyBase: string): void {
  const sessions = [...new Set(items.map((i) => i.session_id ?? ""))];
  for (const sid of sessions) {
    const inS = items.filter((i) => (i.session_id ?? "") === sid);
    const first = inS[0];
    if (!sid || !first) {
      for (const i of inS) c.out.push(itemRow(c, i));
      continue;
    }
    const newest = Math.max(...inS.map((i) => i.updated_at));
    c.out.push({
      kind: "session",
      key: `${keyBase}/s:${sid}`,
      sourceId: c.lib.source.id,
      agent: agentLabel(first.agent),
      agentId: first.agent,
      repo: first.repo ? repoName(first.repo) : "",
      short: shortSession(sid),
      when: shortAgo(newest, c.now),
    });
    for (const i of inS) c.out.push(itemRow(c, i));
  }
}

function group(c: Ctx, key: string, title: string, detail: string, online?: boolean): void {
  const sourceId = c.lib.source.id;
  c.out.push({ kind: "group", key: `${sourceId}/${key}`, sourceId, title, detail, ...(online === undefined ? {} : { online }) });
}

function machineOrder(c: Ctx, items: LibraryItem[]): string[] {
  return clientOrder(c, items, "m:");
}

/** The server's order for one kind of client group, then any key it didn't list. */
function clientOrder(c: Ctx, items: LibraryItem[], prefix: string): string[] {
  const keys = (c.lib.counts?.clients ?? []).map((m) => m.key).filter((k) => k.startsWith(prefix));
  for (const i of items) if (i.groups.client.startsWith(prefix) && !keys.includes(i.groups.client)) keys.push(i.groups.client);
  return keys;
}

function machineHeading(c: Ctx, key: string, items: LibraryItem[]): void {
  const id = key.slice(2);
  const m = c.lib.machines.find((x) => x.id === id);
  const name = m?.name ?? c.lib.counts?.clients.find((x) => x.key === key)?.name ?? id;
  const seen = m?.seenAgo ? `seen ${m.seenAgo === "now" ? "a moment" : m.seenAgo} ago` : "";
  // Without the server nobody knows whether it is offline, only when it was last seen.
  const away = c.lib.reachable && seen ? `offline · ${seen}` : seen || "offline";
  const state = m?.online ? "online" : away;
  const sessions = new Set(items.map((i) => i.session_id).filter(Boolean)).size;
  group(c, key, name, `${state} · ${plural(sessions, "session", "sessions")}`, m?.online ?? false);
}

/** Yours, then your phones and browsers by name, then each CLI with its sessions, then what others shared. */
function byClient(c: Ctx, items: LibraryItem[]): void {
  const yours = items.filter((i) => i.groups.client === "yours");
  if (yours.length) {
    group(c, "yours", "Yours", "canvases and uploads you added");
    for (const i of yours) c.out.push(itemRow(c, i));
  }
  for (const key of clientOrder(c, items, "c:")) {
    const inC = items.filter((i) => i.groups.client === key);
    const first = inC[0];
    if (!first) continue;
    const name = c.lib.counts?.clients.find((x) => x.key === key)?.name || first.client_name || key.slice(2);
    group(c, key, name, "what you added there");
    for (const i of inC) c.out.push(itemRow(c, i));
  }
  for (const key of machineOrder(c, items)) {
    const inM = items.filter((i) => i.groups.client === key);
    if (!inM.length) continue;
    machineHeading(c, key, inM);
    pushSessions(c, inM, `${c.lib.source.id}/${key}`);
  }
  const shared = items.filter((i) => i.groups.client === "shared");
  if (shared.length) {
    group(c, "shared", "Shared with you", "");
    pushSessions(c, shared, `${c.lib.source.id}/shared`);
  }
}

const AUTHOR_GROUPS: readonly [string, string][] = [
  ["yours", "Yours"],
  ["agents", "From agents"],
  ["shared", "Shared with you"],
];

function byAuthor(c: Ctx, items: LibraryItem[]): void {
  for (const [key, title] of AUTHOR_GROUPS) {
    const inG = items.filter((i) => i.groups.author === key);
    if (!inG.length) continue;
    group(c, `a:${key}`, title, "");
    for (const i of inG) c.out.push(itemRow(c, i));
  }
}

export function libraryRows(libs: SourceLibrary[], groupBy: GroupBy, opts: LibraryRowOptions): LibraryRow[] {
  const many = opts.sourceNames ?? libs.length >= 2;
  const out: LibraryRow[] = [];
  const shown = libs.filter((l) => l.signedIn);
  if (shown.some((l) => starredRows(l.items, l.starred).length > 0)) {
    out.push({ kind: "starred", key: "starred" });
    for (const lib of shown) {
      const c: Ctx = { lib, now: opts.now, many, out };
      for (const i of starredRows(lib.items, lib.starred)) out.push(itemRow(c, i, "star/"));
    }
  }
  for (const lib of libs) {
    const c: Ctx = { lib, now: opts.now, many, out };
    if (many)
      out.push({
        kind: "band",
        key: `band/${lib.source.id}`,
        sourceId: lib.source.id,
        name: lib.source.name,
        detail: bandDetail(lib),
        signedOut: !lib.signedIn,
      });
    if (!lib.signedIn) continue;
    const rest = lib.items.filter((i) => !i.starred);
    if (groupBy === "client") byClient(c, rest);
    else if (groupBy === "author") byAuthor(c, rest);
    else for (const i of rest) out.push(itemRow(c, i));
  }
  return out;
}
