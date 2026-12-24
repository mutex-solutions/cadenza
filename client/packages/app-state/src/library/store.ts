import type { LibraryCounts, LibraryItem } from "@cadenza/app-transport/api";
import { ApiError, type Client } from "@cadenza/app-transport";
import { NO_FILTERS, toQuery, type GroupBy, type LibraryFilters } from "./filters.ts";
import { MAX_LIMIT, starredBeyond } from "./starred.ts";

export interface LibraryState {
  filters: LibraryFilters;
  groupBy: GroupBy;
  /** What's loaded so far, newest change first. */
  items: LibraryItem[];
  /** Starred rows further down than `items` goes; a row can be in both. */
  starred: LibraryItem[];
  /** Counts over the whole library, from the first page. */
  counts?: LibraryCounts;
  /** The cursor of the next page; undefined when everything is loaded. */
  next?: string;
  /** True once the first page has arrived. */
  ready: boolean;
  loading: boolean;
  loadingMore: boolean;
  error?: ApiError;
}

export interface LibraryStoreOptions {
  client: Client;
  /** Rows per page. Default 50. */
  pageSize?: number;
  /** Typing in search and bursts of changes are fetched once after this delay. Default 150 ms. */
  debounceMs?: number;
  groupBy?: GroupBy;
}

function asApiError(e: unknown): ApiError {
  return e instanceof ApiError ? e : new ApiError("network", e instanceof Error ? e.message : String(e), 0);
}

/** One server's library; the full page and the sidebar share one store, so they always agree. */
export class LibraryStore {
  private state: LibraryState;
  private readonly listeners = new Set<(s: LibraryState) => void>();
  private readonly client: Client;
  private readonly pageSize: number;
  private readonly debounceMs: number;
  private timer: ReturnType<typeof setTimeout> | undefined;
  /** Bumped by every first-page request; older answers are dropped. */
  private seq = 0;

  constructor(o: LibraryStoreOptions) {
    this.client = o.client;
    this.pageSize = o.pageSize ?? 50;
    this.debounceMs = o.debounceMs ?? 150;
    this.state = {
      filters: NO_FILTERS,
      groupBy: o.groupBy ?? "client",
      items: [],
      starred: [],
      ready: false,
      loading: false,
      loadingMore: false,
    };
  }

  getState = (): LibraryState => this.state;

  subscribe = (fn: (s: LibraryState) => void): (() => void) => {
    this.listeners.add(fn);
    return () => this.listeners.delete(fn);
  };

  private set(patch: Partial<LibraryState>): void {
    this.state = { ...this.state, ...patch };
    for (const f of this.listeners) f(this.state);
  }

  /** Changes the filters and fetches again; typing in search waits a moment so each key isn't a request. */
  setFilters(next: LibraryFilters | ((f: LibraryFilters) => LibraryFilters)): void {
    const filters = typeof next === "function" ? next(this.state.filters) : next;
    const typing = filters.q !== this.state.filters.q;
    // Ignore the previous search even during the debounce window.
    if (typing) this.seq++;
    this.set({ filters, loading: true, next: undefined, starred: [] });
    if (typing) this.schedule();
    else void this.reload();
  }

  setGroupBy(groupBy: GroupBy): void {
    this.set({ groupBy });
  }

  /** Fetches the first page again, as many rows as are loaded now so the list doesn't shrink under you. */
  async reload(): Promise<void> {
    clearTimeout(this.timer);
    const seq = ++this.seq;
    const limit = Math.min(MAX_LIMIT, Math.max(this.pageSize, this.state.items.length));
    this.set({ loading: true });
    try {
      const query = toQuery(this.state.filters, undefined, limit);
      const page = await this.client.call("library", { query });
      if (seq !== this.seq) return;
      this.set({ items: page.items, counts: page.counts, next: page.next || undefined, ready: true, loading: false, error: undefined });
      // The page shows without waiting for these; when they fail, the next reload asks again.
      const starred = await starredBeyond(this.client, query, page).catch(() => undefined);
      if (starred && seq === this.seq) this.set({ starred });
    } catch (e) {
      if (seq !== this.seq) return;
      this.set({ loading: false, ready: true, error: asApiError(e) });
    }
  }

  /** Loads the next page, if there is one and none is loading. */
  async loadMore(): Promise<void> {
    const { next, loadingMore } = this.state;
    if (!next || loadingMore) return;
    const seq = this.seq;
    this.set({ loadingMore: true });
    try {
      const page = await this.client.call("library", { query: toQuery(this.state.filters, next, this.pageSize) });
      if (seq !== this.seq) return this.set({ loadingMore: false });
      const have = new Set(this.state.items.map((i) => i.id));
      const items = [...this.state.items, ...page.items.filter((i) => !have.has(i.id))];
      this.set({ items, next: page.next || undefined, loadingMore: false });
    } catch (e) {
      this.set({ loadingMore: false, error: asApiError(e) });
    }
  }

  /** Something changed on the server (the live stream): fetch again once things settle. */
  changed(): void {
    this.schedule();
  }

  private schedule(): void {
    clearTimeout(this.timer);
    this.timer = setTimeout(() => void this.reload(), this.debounceMs);
  }

  /** Stars or unstars at once, and puts it back if the server says no. */
  async setStar(id: string, on: boolean): Promise<void> {
    const flip = (v: boolean) => {
      const mark = (list: LibraryItem[]) => list.map((i) => (i.id === id ? { ...i, starred: v } : i));
      const counts = this.state.counts && { ...this.state.counts, starred: Math.max(0, this.state.counts.starred + (v ? 1 : -1)) };
      this.set({ items: mark(this.state.items), starred: mark(this.state.starred), counts });
    };
    const was = !![...this.state.items, ...this.state.starred].find((i) => i.id === id)?.starred;
    if (was === on) return;
    flip(on);
    // A first page asked for before this still has the old star: its answer is dropped and asked for again.
    const stale = this.state.loading;
    if (stale) this.seq++;
    try {
      await this.client.call(on ? "star" : "unstar", { params: { id } });
    } catch (e) {
      flip(was);
      throw asApiError(e);
    } finally {
      if (stale) void this.reload();
    }
  }

  /** Opening an artifact read it: its row loses the new mark now, without waiting for the next reload. */
  markSeen(id: string): void {
    const { items, starred } = this.state;
    if (![...items, ...starred].some((i) => i.id === id && i.unread)) return;
    const seen = (list: LibraryItem[]) => list.map((i) => (i.id === id && i.unread ? { ...i, unread: false } : i));
    this.set({ items: seen(items), starred: seen(starred) });
  }

  /** Stops pending work and clears the signed-in account's data, e.g. on sign-out. */
  stop(): void {
    clearTimeout(this.timer);
    this.seq++;
    this.set({
      filters: NO_FILTERS,
      items: [],
      starred: [],
      counts: undefined,
      next: undefined,
      ready: false,
      loading: false,
      loadingMore: false,
      error: undefined,
    });
  }
}
