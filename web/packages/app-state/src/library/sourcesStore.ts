// The library store the screens subscribe to: it loads every source's first
// page with the current filter, pages further on demand, and keeps what it
// had when a source can't be reached (R44, R90). Components never fetch.
import type { LibraryCounts, LibraryItem, LibraryPage, Machine } from "@cadenza/app-transport/api";
import { ApiError, type Client } from "@cadenza/app-transport";
import { timeAgo } from "../format.ts";
import { HOSTED_URL, sourceId, type Source } from "../sources/sources.ts";
import { EMPTY_FILTER, toLibraryQuery, type LibraryFilter } from "./sourceFilter.ts";
import type { LibraryMachine, SourceLibrary } from "./rows.ts";

/** A machine seen this recently counts as online. */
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
  loading: boolean;
  refreshing: boolean;
  error: string | null;
  filter: LibraryFilter;
}

/** Options for SourcesLibraryStore. */
export interface SourcesLibraryStoreOptions {
  connections: SourceConnection[];
  now?: () => number;
  pageSize?: number;
}

interface Loaded {
  items: LibraryItem[];
  counts?: LibraryCounts;
  next?: string;
  machines: Machine[];
  signedIn: boolean;
  reachable: boolean;
  lastOk?: number;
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

/** SourcesLibraryStore holds the merged library of every source. */
export class SourcesLibraryStore {
  private readonly conns: SourceConnection[];
  private readonly now: () => number;
  private readonly pageSize: number;
  private readonly loaded = new Map<string, Loaded>();
  private readonly listeners = new Set<() => void>();
  private gen = 0;
  private state: SourcesLibraryState = { libs: [], loading: false, refreshing: false, error: null, filter: EMPTY_FILTER };

  constructor(opts: SourcesLibraryStoreOptions) {
    this.conns = opts.connections;
    this.now = opts.now ?? Date.now;
    this.pageSize = opts.pageSize ?? DEFAULT_PAGE;
  }

  /** subscribe calls fn after every change; returns the unsubscribe. */
  subscribe = (fn: () => void): (() => void) => {
    this.listeners.add(fn);
    return () => this.listeners.delete(fn);
  };

  /** getState is the current snapshot; the same object until something changes. */
  getState = (): SourcesLibraryState => this.state;

  /** setFilter applies a filter and reloads every source's first page. */
  async setFilter(f: LibraryFilter): Promise<void> {
    this.set({ filter: f, loading: true, error: null });
    await this.reloadAll();
    this.set({ loading: false });
  }

  /** refresh reloads everything (pull to refresh). */
  async refresh(): Promise<void> {
    this.set({ refreshing: true, error: null });
    await this.reloadAll();
    this.set({ refreshing: false });
  }

  /** loadMore loads a source's next page, if it has one. */
  async loadMore(id: string): Promise<void> {
    const conn = this.conns.find((c) => c.source.id === id);
    const had = this.loaded.get(id);
    const query = conn && toLibraryQuery(this.state.filter, id);
    if (!conn?.client || !had?.next || !query) return;
    const gen = this.gen;
    try {
      const page = await conn.client.call("library", { query: { ...query, limit: this.pageSize, cursor: had.next } });
      if (gen !== this.gen) return;
      this.loaded.set(id, { ...had, items: [...had.items, ...page.items], next: page.next });
      this.publish();
    } catch (err) {
      this.failed(id, had, err);
    }
  }

  /** star stars or unstars an artifact at once, and puts it back if the server refuses. */
  async star(id: string, artifactId: string, on: boolean): Promise<void> {
    const conn = this.conns.find((c) => c.source.id === id);
    if (!conn?.client || !this.loaded.has(id)) return;
    this.setStarred(id, artifactId, on);
    try {
      await conn.client.call(on ? "star" : "unstar", { params: { id: artifactId } });
    } catch (err) {
      this.setStarred(id, artifactId, !on);
      this.set({ error: errorText(err) });
    }
  }

  private setStarred(id: string, artifactId: string, on: boolean): void {
    const had = this.loaded.get(id);
    if (!had) return;
    this.loaded.set(id, { ...had, items: had.items.map((i) => (i.id === artifactId ? { ...i, starred: on } : i)) });
    this.publish();
  }

  /**
   * reload quietly reloads one source's first page (or every source's), for
   * a change its event stream reported: no loading flag, and what is shown
   * stays until the new page arrives.
   */
  async reload(id?: string): Promise<void> {
    if (id === undefined) return this.reloadAll();
    const conn = this.conns.find((c) => c.source.id === id);
    if (conn) await this.loadFirst(conn, this.gen);
  }

  private async reloadAll(): Promise<void> {
    const gen = ++this.gen;
    await Promise.all(this.conns.map((c) => this.loadFirst(c, gen)));
  }

  private async loadFirst(conn: SourceConnection, gen: number): Promise<void> {
    const id = conn.source.id;
    const had = this.loaded.get(id);
    const query = toLibraryQuery(this.state.filter, id);
    const queryKey = query ? JSON.stringify(query) : "";
    if (!conn.client) {
      this.loaded.set(id, { items: [], machines: [], signedIn: false, reachable: true, query: queryKey });
      return this.publish();
    }
    if (!query) return this.publish();
    // Keep how many rows the person already loaded when reloading the same view.
    const loaded = had?.query === queryKey ? had.items.length : 0;
    const limit = Math.max(this.pageSize, loaded);
    try {
      const [page, machines] = await Promise.all([
        conn.client.call("library", { query: { ...query, limit } }),
        conn.client.call("machines"),
      ]);
      if (gen !== this.gen) return;
      this.loaded.set(id, this.fromPage(page, machines.machines, queryKey));
      this.publish();
    } catch (err) {
      if (gen === this.gen) this.failed(id, had, err);
    }
  }

  private fromPage(page: LibraryPage, machines: Machine[], query: string): Loaded {
    return {
      items: page.items,
      counts: page.counts,
      next: page.next,
      machines,
      signedIn: true,
      reachable: true,
      lastOk: this.now(),
      query,
    };
  }

  private failed(id: string, had: Loaded | undefined, err: unknown): void {
    const base: Loaded = had ?? { items: [], machines: [], signedIn: true, reachable: true, query: "" };
    if (err instanceof ApiError && err.unauthorized) this.loaded.set(id, { ...base, items: [], signedIn: false });
    else if (err instanceof ApiError && err.offline) this.loaded.set(id, { ...base, reachable: false });
    else this.state = { ...this.state, error: errorText(err) };
    this.publish();
  }

  private toLib(conn: SourceConnection, l: Loaded): SourceLibrary {
    const now = this.now();
    const machines: LibraryMachine[] = l.machines.map((m) => {
      const online = m.last_seen_at > 0 && now - m.last_seen_at < ONLINE_WITHIN_MS;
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
      ...(l.counts ? { counts: l.counts } : {}),
      machines,
    };
  }

  private publish(): void {
    const libs: SourceLibrary[] = [];
    for (const c of this.conns) {
      const l = this.loaded.get(c.source.id);
      const kept = !c.client || toLibraryQuery(this.state.filter, c.source.id) !== null;
      if (l && kept) libs.push(this.toLib(c, l));
    }
    this.set({ libs });
  }

  private set(patch: Partial<SourcesLibraryState>): void {
    this.state = { ...this.state, ...patch };
    for (const fn of this.listeners) fn();
  }
}
