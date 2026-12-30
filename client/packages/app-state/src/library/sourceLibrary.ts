// One source's library as the phone's store holds it, and as the screen gets it.
import { ApiError, errorLine, type Client } from "@cadenza/app-transport";
import type { LibraryCounts, LibraryItem, Machine } from "@cadenza/app-transport/api";
import { timeAgo } from "../format.ts";
import { askLibrary, OlderServer } from "./askLibrary.ts";
import { HOSTED_URL, sourceId } from "../sources/address.ts";
import type { Source } from "../sources/sources.ts";
import type { LibraryMachine, SourceLibrary } from "./rows.ts";
import { EMPTY_VIEW, olderView, type LibraryView } from "./view.ts";

const ONLINE_WITHIN_MS = 5 * 60_000;

/** A source and its API client; no client means signed out there. */
export interface SourceConnection {
  source: Source;
  client: Client | null;
  /** How the band names the server's mode: "Local", "Public", "Hosted". Absent until the server has said it. */
  mode?: string;
}

/** What was last loaded of a source. */
export interface Loaded {
  /** The rows, and the order they keep on screen. */
  view: LibraryView;
  machines: Machine[];
  signedIn: boolean;
  reachable: boolean;
  lastOk?: number;
  /** These rows are the kept ones from an earlier run: the server has not answered yet. */
  fromKept?: boolean;
  /** The server is too old for the filter: it gave no rows. */
  older?: boolean;
  /** The filter query these rows were loaded with, so a reload keeps the same rows. */
  query: string;
}

/** A source's library as it last loaded, kept on the device so it shows when the source can't be reached. */
export interface KeptLibrary {
  /** A first page kept separately, also when a read mark changes on it. */
  fallback?: true;
  items: LibraryItem[];
  /** Starred rows further down than `items` goes. */
  starred?: LibraryItem[];
  counts?: LibraryCounts;
  machines: Machine[];
  /** When it loaded. */
  at: number;
}

/** Where each source's last library is kept between runs of the app. */
export interface KeptLibraries {
  load(sourceId: string): Promise<KeptLibrary | undefined>;
  save(sourceId: string, lib: KeptLibrary): Promise<void>;
}

// One attempt per connection, even if the person keeps typing or another source rebuilds the library.
const checked = new WeakSet<Client>();

/** A search can already be on when someone signs in. Keep one ordinary page without changing the screen. */
export async function keepFirst(kept: KeptLibraries, conn: SourceConnection, loaded: Loaded, limit: number): Promise<void> {
  const {
    client,
    source: { id },
  } = conn;
  if (!client || checked.has(client) || loaded.lastOk === undefined) return;
  checked.add(client);
  if (await kept.load(id)) return;
  const { items, counts } = await askLibrary(client, { limit });
  if (!(await kept.load(id))) await kept.save(id, { items, counts, machines: loaded.machines, at: loaded.lastOk, fallback: true });
}

/**
 * The kept copy with an artifact read, unless it changed after `until`: offline, the next filter or start of the app
 * shows that one.
 */
export function readKept(kept: KeptLibraries | undefined, sourceId: string, artifactId: string, until: number): void {
  const isNew = (i: LibraryItem) => i.id === artifactId && !!i.unread && i.updated_at <= until;
  const row = (list: LibraryItem[]) => list.map((i) => (isNew(i) ? { ...i, unread: false } : i));
  void kept
    ?.load(sourceId)
    .then((k) => {
      if (!k || (!k.items.some(isNew) && !k.starred?.some(isNew))) return undefined;
      return kept.save(sourceId, { ...k, items: row(k.items), ...(k.starred ? { starred: row(k.starred) } : {}) });
    })
    .catch(() => undefined);
}

function hostOf(url: string): string {
  try {
    return new URL(url).host;
  } catch {
    return url;
  }
}

/** Counts as they were when nobody asks the server any more: only the rows at hand count. */
function savedView(v: LibraryView): LibraryView {
  return { ...v, next: undefined, sessions: undefined, stillReading: undefined };
}

/** What the screen gets of a source: its rows, and its computers with who is online. */
export function sourceLibrary(conn: SourceConnection, l: Loaded, now: number): SourceLibrary {
  const machines: LibraryMachine[] = l.machines.map((m) => {
    // Out of reach, nobody can say who is online now: only when each was last seen.
    const online = l.reachable && m.last_seen_at > 0 && now - m.last_seen_at < ONLINE_WITHIN_MS;
    return { id: m.id, name: m.name, online, ...(online || !m.last_seen_at ? {} : { seenAgo: timeAgo(m.last_seen_at, now) }) };
  });
  const mode = conn.mode ?? (conn.source.id === sourceId(HOSTED_URL) ? "Hosted" : undefined);
  const view = l.reachable && !l.fromKept ? l.view : savedView(l.view);
  const staleFor = !l.reachable && l.lastOk ? timeAgo(l.lastOk, now) : undefined;
  return {
    source: { id: conn.source.id, name: conn.source.name, host: hostOf(conn.source.url), ...(mode && { mode }) },
    signedIn: l.signedIn,
    reachable: l.reachable,
    ...(l.fromKept ? { fromKept: true } : {}),
    ...(staleFor ? { staleFor } : {}),
    ...(l.older ? { older: true } : {}),
    items: view.items,
    starred: view.starred,
    ...(view.counts ? { counts: view.counts } : {}),
    view,
    machines,
  };
}

/** What stays of a source that gave no library: `loaded` when that changes, `error` when the person must read why. */
export function whenFailed(had: Loaded | undefined, err: unknown, query: string): { loaded?: Loaded; error?: string } {
  const base: Loaded = had ?? { view: EMPTY_VIEW, machines: [], signedIn: true, reachable: true, query: "" };
  if (err instanceof ApiError && err.unauthorized) {
    return { loaded: { view: EMPTY_VIEW, machines: [], signedIn: false, reachable: base.reachable, query: base.query } };
  }
  // Too old for the filter: it keeps its heading and its computers, and says so in place of rows.
  if (err instanceof OlderServer) {
    return { loaded: { ...base, view: olderView(base.view), signedIn: true, reachable: true, fromKept: false, older: true, query } };
  }
  if (err instanceof ApiError && err.offline) return { loaded: { ...base, reachable: false } };
  // Rows kept from an earlier run are not today's: they show as saved until the server gives the library.
  return { ...(base.fromKept && { loaded: { ...base, reachable: false } }), error: errorLine(err) };
}
