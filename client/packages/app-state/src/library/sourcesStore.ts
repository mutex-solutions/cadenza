// The merged library of every source; it keeps what it had when a source can't be reached.
import type { LibraryCounts, LibraryItem, LibraryPage, Machine } from "@cadenza/app-transport/api";
import { ApiError, type Client } from "@cadenza/app-transport";
import { timeAgo } from "../format.ts";
import { HOSTED_URL, sourceId, type Source } from "../sources/sources.ts";
import { EMPTY_FILTER, toLibraryQuery, type LibraryFilter } from "./sourceFilter.ts";
import type { LibraryMachine, SourceLibrary } from "./rows.ts";
import { filterSaved } from "./savedFilter.ts";
import { MAX_LIMIT, starredBeyond } from "./starred.ts";

const ONLINE_WITHIN_MS = 5 * 60_000;
const DEFAULT_PAGE = 50;

/** A source and its API client; no client means signed out there. */
export interface SourceConnection {
  source: Source;
  client: Client | null;
  /** How the band names the server's mode: "Local", "Public", "Hosted". */
  mode?: string;
}

/** What the library screen shows. */
export interface SourcesLibraryState {
  /** Sources the filter keeps, in connection order. */
  libs: SourceLibrary[];
  /** Every loaded source, whatever the filter: Where's choices, so picking one source still offers the others. */
  allLibs: SourceLibrary[];
  loading: boolean;
  refreshing: boolean;
  error: string | null;
  filter: LibraryFilter;
}

/** A source's library as it last loaded, kept on the device so it shows when the source can't be reached. */
export interface KeptLibrary {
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

export interface SourcesLibraryStoreOptions {
  connections: SourceConnection[];
  now?: () => number;
  pageSize?: number;
  /** Keeps each source's unfiltered library for a start without the server; without it nothing is kept. */
  kept?: KeptLibraries;
}

/** The query of the library with no filter: the one view that is kept. */
const PLAIN = JSON.stringify(toLibraryQuery(EMPTY_FILTER, ""));

interface Loaded {
  items: LibraryItem[];
  starred?: LibraryItem[];
  counts?: LibraryCounts;
  next?: string;
  machines: Machine[];
  signedIn: boolean;
  reachable: boolean;
  lastOk?: number;
  /** These rows are the kept ones from an earlier run: the server has not answered yet. */
  fromKept?: boolean;
  /** The filter query these rows were loaded with, so a reload keeps the same rows. */
  query: string;
}

function hostOf(url: string): string {
  try {
    return new URL(url).host;
  } catch {
    return url;
  }
}

function errorText(err: unknown): string {
  return err instanceof Error ? err.message : String(err);
}

export class SourcesLibraryStore {
  private readonly conns: SourceConnection[];
  private readonly now: () => number;
  private readonly pageSize: number;
  private readonly kept: KeptLibraries | undefined;
  private readonly loaded = new Map<string, Loaded>();
  /** Each source's unfiltered rows, every page of them, while a filter shows others: what a search offline looks through. */
  private readonly whole = new Map<string, Loaded>();
  private readonly listeners = new Set<() => void>();
  private readonly reloadSeq = new Map<string, number>();
  private readonly moreVersion = new Map<string, number>();
  private gen = 0;
  private state: SourcesLibraryState = { libs: [], allLibs: [], loading: false, refreshing: false, error: null, filter: EMPTY_FILTER };

  constructor(opts: SourcesLibraryStoreOptions) {
    this.conns = opts.connections;
    this.now = opts.now ?? Date.now;
    this.pageSize = opts.pageSize ?? DEFAULT_PAGE;
    this.kept = opts.kept;
    // Nothing is known until the first load: without this the first render reads as an empty library.
    this.state = { ...this.state, loading: opts.connections.length > 0 };
  }

  subscribe = (fn: () => void): (() => void) => {
    this.listeners.add(fn);
    return () => this.listeners.delete(fn);
  };

  /** The current snapshot; the same object until something changes. */
  getState = (): SourcesLibraryState => this.state;

  /** Applies a filter and reloads every source's first page. */
  async setFilter(f: LibraryFilter): Promise<void> {
    this.set({ filter: f, loading: true, error: null });
    await this.reloadAll();
  }

  /** Reloads everything (pull to refresh). */
  async refresh(): Promise<void> {
    this.set({ refreshing: true, error: null });
    await this.reloadAll();
    this.set({ refreshing: false });
  }

  /** Loads a source's next page, if it has one. */
  async loadMore(id: string): Promise<void> {
    const conn = this.conns.find((c) => c.source.id === id);
    const had = this.loaded.get(id);
    const query = conn && toLibraryQuery(this.state.filter, id);
    const queryKey = query ? JSON.stringify(query) : "";
    if (!conn?.client || !had?.next || !query || had.query !== queryKey) return;
    const cursor = had.next;
    const gen = this.gen;
    try {
      const page = await conn.client.call("library", { query: { ...query, limit: this.pageSize, cursor } });
      if (gen !== this.gen) return;
      const cur = this.loaded.get(id);
      if (!cur || cur.query !== queryKey) return;
      const have = new Set(cur.items.map((i) => i.id));
      const items = [...cur.items, ...page.items.filter((i) => !have.has(i.id))];
      this.moreVersion.set(id, (this.moreVersion.get(id) ?? 0) + 1);
      this.loaded.set(id, { ...cur, items, next: page.next });
      if (queryKey === PLAIN)
        this.keep(id, { items, starred: cur.starred, counts: cur.counts, machines: cur.machines, at: cur.lastOk ?? this.now() });
      this.publish();
    } catch (err) {
      if (gen !== this.gen) return;
      this.failed(id, this.loaded.get(id) ?? had, err);
    }
  }

  /** Stars or unstars an artifact at once, and puts it back if the server refuses. */
  async star(id: string, artifactId: string, on: boolean): Promise<void> {
    const conn = this.conns.find((c) => c.source.id === id);
    if (!conn?.client || !this.loaded.has(id)) return;
    this.patchRow(id, artifactId, { starred: on });
    try {
      await conn.client.call(on ? "star" : "unstar", { params: { id: artifactId } });
    } catch (err) {
      this.patchRow(id, artifactId, { starred: !on });
      this.set({ error: errorText(err) });
    }
  }

  /** Opening an artifact read it: its row loses the new mark now, without waiting for the next reload. */
  markSeen(id: string, artifactId: string): void {
    const isNew = (i: LibraryItem) => i.id === artifactId && !!i.unread;
    const shows = (l: { items: LibraryItem[]; starred?: LibraryItem[] }) => l.items.some(isNew) || !!l.starred?.some(isNew);
    const row = (list: LibraryItem[]) => list.map((i) => (isNew(i) ? { ...i, unread: false } : i));
    const seen = <T extends { items: LibraryItem[]; starred?: LibraryItem[] }>(l: T): T => ({
      ...l,
      items: row(l.items),
      ...(l.starred ? { starred: row(l.starred) } : {}),
    });
    // The kept copy too: offline, the next filter or start of the app shows that one.
    void this.kept
      ?.load(id)
      .then((k) => (k && shows(k) ? this.kept?.save(id, seen(k)) : undefined))
      .catch(() => undefined);
    const whole = this.whole.get(id);
    if (whole) this.whole.set(id, seen(whole));
    const had = this.loaded.get(id);
    if (!had || !shows(had)) return;
    this.loaded.set(id, seen(had));
    this.publish();
  }

  private patchRow(id: string, artifactId: string, patch: Partial<LibraryItem>): void {
    const had = this.loaded.get(id);
    if (!had) return;
    const row = (list: LibraryItem[]) => list.map((i) => (i.id === artifactId ? { ...i, ...patch } : i));
    this.loaded.set(id, { ...had, items: row(had.items), ...(had.starred ? { starred: row(had.starred) } : {}) });
    this.publish();
  }

  /** Quietly reloads one source's first page (or every source's): what is shown stays until the new page arrives. */
  async reload(id?: string): Promise<void> {
    if (id === undefined) return this.reloadAll();
    const conn = this.conns.find((c) => c.source.id === id);
    if (conn) await this.loadFirst(conn, this.gen);
  }

  private async reloadAll(): Promise<void> {
    const gen = ++this.gen;
    try {
      await Promise.all(this.conns.map((c) => this.loadFirst(c, gen)));
    } finally {
      // Only the newest load ends it: the answers of a replaced one were dropped, so the library is still unknown.
      if (gen === this.gen) this.set({ loading: false });
    }
  }

  private async loadFirst(conn: SourceConnection, gen: number): Promise<void> {
    const id = conn.source.id;
    const had = this.loaded.get(id);
    const query = toLibraryQuery(this.state.filter, id);
    const queryKey = query ? JSON.stringify(query) : "";
    if (had?.query === PLAIN && had.signedIn) this.whole.set(id, had);
    if (!conn.client) {
      this.whole.delete(id);
      this.loaded.set(id, { items: [], machines: [], signedIn: false, reachable: true, query: queryKey });
      return this.publish();
    }
    if (!query) return this.publish();
    if (this.kept && !had && queryKey === PLAIN) await this.showKept(this.kept, id, gen);
    const seq = (this.reloadSeq.get(id) ?? 0) + 1;
    this.reloadSeq.set(id, seq);
    const beforeMore = this.moreVersion.get(id) ?? 0;
    // Keep how many rows the person already loaded when reloading the same view.
    const want = Math.max(this.pageSize, had?.query === queryKey ? had.items.length : 0);
    try {
      const [first, machines] = await Promise.all([
        conn.client.call("library", { query: { ...query, limit: Math.min(MAX_LIMIT, want) } }),
        conn.client.call("machines"),
      ]);
      let items = first.items;
      let next = first.next;
      while (items.length < want && next) {
        if (gen !== this.gen || seq !== this.reloadSeq.get(id)) return;
        const cursor = next;
        const more: LibraryPage = await conn.client.call("library", {
          query: { ...query, limit: Math.min(MAX_LIMIT, want - items.length), cursor },
        });
        items = [...items, ...more.items];
        next = more.next;
        if (more.items.length === 0 || next === cursor) break;
      }
      const before = had?.query === queryKey ? had.starred : undefined;
      const starred = await starredBeyond(conn.client, query, { ...first, items, next }).catch(() => before ?? []);
      if (gen !== this.gen || seq !== this.reloadSeq.get(id)) return;
      const current = this.loaded.get(id);
      if (current?.query === queryKey && (this.moreVersion.get(id) ?? 0) !== beforeMore && current.items.length > items.length) {
        return; // a page arrived while this reload was in flight; don't shrink the list
      }
      const at = this.now();
      this.loaded.set(id, {
        items,
        starred,
        counts: first.counts,
        next,
        machines: machines.machines,
        signedIn: true,
        reachable: true,
        lastOk: at,
        query: queryKey,
      });
      if (queryKey === PLAIN) this.keep(id, { items, starred, counts: first.counts, machines: machines.machines, at });
      this.publish();
    } catch (err) {
      const current = () => gen === this.gen && seq === this.reloadSeq.get(id);
      if (!current()) return;
      const shown = this.loaded.get(id) ?? had;
      // The rows on screen answer another filter: the saved library answers this one.
      const other = err instanceof ApiError && err.offline && shown?.query !== queryKey;
      const base = other ? await this.fromSaved(id, shown, queryKey) : shown;
      if (current()) this.failed(id, base, err);
    }
  }

  /** What the current filter keeps of the saved library, or of the rows at hand when none is saved. */
  private async fromSaved(id: string, had: Loaded | undefined, query: string): Promise<Loaded | undefined> {
    const whole = had?.query === PLAIN ? had : this.whole.get(id);
    const kept = whole ? undefined : await this.kept?.load(id).catch(() => undefined);
    const rows = whole ?? (kept ? { ...kept, lastOk: kept.at } : had);
    if (!rows) return undefined;
    const items = filterSaved(rows.items, this.state.filter);
    const plain = query === PLAIN;
    return {
      items,
      ...(rows.starred ? { starred: filterSaved(rows.starred, this.state.filter) } : {}),
      ...(rows.counts ? { counts: plain ? rows.counts : { ...rows.counts, matching: items.length } } : {}),
      machines: rows.machines,
      signedIn: true,
      reachable: false,
      ...(rows.lastOk === undefined ? {} : { lastOk: rows.lastOk }),
      fromKept: true,
      query,
    };
  }

  private keep(id: string, lib: KeptLibrary): void {
    void this.kept?.save(id, lib).catch(() => undefined);
  }

  /** Shows what was kept from the last run until the server answers; it stays, marked as saved, when the server can't be reached. */
  private async showKept(from: KeptLibraries, id: string, gen: number): Promise<void> {
    const kept = await from.load(id).catch(() => undefined);
    if (!kept || gen !== this.gen || this.loaded.has(id)) return;
    const { at, ...rows } = kept;
    this.loaded.set(id, { ...rows, signedIn: true, reachable: true, lastOk: at, fromKept: true, query: PLAIN });
    this.publish();
  }

  private failed(id: string, had: Loaded | undefined, err: unknown): void {
    const base: Loaded = had ?? { items: [], machines: [], signedIn: true, reachable: true, query: "" };
    if (err instanceof ApiError && err.unauthorized) {
      this.whole.delete(id);
      this.loaded.set(id, { items: [], machines: [], signedIn: false, reachable: base.reachable, query: base.query });
    } else if (err instanceof ApiError && err.offline) {
      this.loaded.set(id, { ...base, reachable: false });
    } else {
      // Rows kept from an earlier run are not today's: they show as saved until the server gives the library.
      if (base.fromKept) this.loaded.set(id, { ...base, reachable: false });
      this.state = { ...this.state, error: errorText(err) };
    }
    this.publish();
  }

  private toLib(conn: SourceConnection, l: Loaded): SourceLibrary {
    const now = this.now();
    const machines: LibraryMachine[] = l.machines.map((m) => {
      // Out of reach, nobody can say who is online now: only when each was last seen.
      const online = l.reachable && m.last_seen_at > 0 && now - m.last_seen_at < ONLINE_WITHIN_MS;
      return { id: m.id, name: m.name, online, ...(online || !m.last_seen_at ? {} : { seenAgo: timeAgo(m.last_seen_at, now) }) };
    });
    const mode = conn.mode ?? (conn.source.id === sourceId(HOSTED_URL) ? "Hosted" : "Local");
    const staleFor = !l.reachable && l.lastOk ? timeAgo(l.lastOk, now) : undefined;
    return {
      source: { id: conn.source.id, name: conn.source.name, host: hostOf(conn.source.url), mode },
      signedIn: l.signedIn,
      reachable: l.reachable,
      ...(staleFor ? { staleFor } : {}),
      items: l.items,
      ...(l.starred ? { starred: l.starred } : {}),
      ...(l.counts ? { counts: l.counts } : {}),
      machines,
    };
  }

  private publish(): void {
    const libs: SourceLibrary[] = [];
    const allLibs: SourceLibrary[] = [];
    for (const c of this.conns) {
      const l = this.loaded.get(c.source.id);
      if (!l) continue;
      const lib = this.toLib(c, l);
      allLibs.push(lib);
      if (!c.client || toLibraryQuery(this.state.filter, c.source.id) !== null) libs.push(lib);
    }
    this.set({ libs, allLibs });
  }

  private set(patch: Partial<SourcesLibraryState>): void {
    this.state = { ...this.state, ...patch };
    for (const fn of this.listeners) fn();
  }
}
