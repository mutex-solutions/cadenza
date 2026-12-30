import type { LibraryItem } from "@cadenza/app-transport/api";
import { ApiError, errorLine, type Client } from "@cadenza/app-transport";
import { askLibrary, OlderServer } from "./askLibrary.ts";
import { BrowserRows, offlineCounts, type LibraryKeeper } from "./keptRows.ts";
import { BOX_ROWS } from "./boxKeys.ts";
import { boxTotal } from "./boxes.ts";
import { toShow, rowsOfBox } from "./spots.ts";
import { bringRest, fillSessions, type ShownView } from "./bringRest.ts";
import { fetchNeeding, fetchPages, fetchRow, fetchStarred, leftLibrary } from "./fetchView.ts";
import { hasBoxes, isFiltered, NO_FILTERS, toQuery, type GroupBy, type LibraryFilters } from "./filters.ts";
import type { LibraryState, LibraryStoreOptions } from "./storeState.ts";
import {
  addPage,
  addStarred,
  dropRow,
  EMPTY_VIEW,
  forgetFound,
  holdView,
  keepBrought,
  olderView,
  openBox,
  patchRow,
  readRow,
  revealRow,
  rowsFor,
  sortView,
  toggleBox,
  unanswered,
  undropRow,
  type Fresh,
  type LibraryView,
} from "./view.ts";

/** How long a new order waits at most for the rows that lie below its first page, so none comes in above the others. */
const BELOW_MS = 3000;

/** What a promise gives within this time, or undefined. */
function within<T>(ms: number, p: Promise<T>): Promise<T | undefined> {
  let timer: ReturnType<typeof setTimeout> | undefined;
  const late = new Promise<undefined>((done) => (timer = setTimeout(() => done(undefined), Math.max(0, ms))));
  return Promise.race([p, late]).finally(() => clearTimeout(timer));
}

function asApiError(e: unknown): ApiError {
  return e instanceof ApiError ? e : new ApiError("network", errorLine(e), 0);
}

/** Keep unchanged rows on refresh. Access and unread changes can leave updated_at untouched. */
function reuseRows(previous: LibraryItem[], incoming: LibraryItem[]): LibraryItem[] {
  if (!previous.length || !incoming.length || previous === incoming) return incoming;
  const byId = new Map(previous.map((i) => [i.id, i]));
  return incoming.map((item) => {
    const old = byId.get(item.id);
    return old && JSON.stringify(old) === JSON.stringify(item) ? old : item;
  });
}

const EMPTY = {
  view: EMPTY_VIEW,
  items: [],
  starred: [],
  counts: undefined,
  next: undefined,
  answered: NO_FILTERS,
  ready: false,
  loading: false,
  loadingMore: false,
  older: undefined,
  brought: undefined,
};

/** One server's library; the full page and the sidebar share one store, so they always agree. */
export class LibraryStore {
  private state: LibraryState;
  private readonly listeners = new Set<(s: LibraryState) => void>();
  private readonly client: Client;
  private readonly kept: LibraryKeeper | undefined;
  private copy: BrowserRows | undefined;
  private readonly pageSize: number;
  private readonly defer: LibraryStoreOptions["defer"];
  private readonly debounceMs: number;
  private readonly now: () => number;
  private timer: ReturnType<typeof setTimeout> | undefined;
  /** Bumped by every first-page request; older answers are dropped. */
  private seq = 0;
  /** Goes up at sign-out: what was asked for before belongs to another account. */
  private life = 0;
  /** The artifact that is open. */
  private current = "";
  /** The next answer makes the order new: the first one, and the first for new filters. */
  private resort = true;
  /** When the order that isn't shown yet was first asked for: changes that ask again don't make it wait longer. */
  private sortSince: number | undefined;
  /** Goes up when rows change under a request for more of a box: that answer is asked for again. */
  private moved = 0;
  /** Goes up when you take a row out of the list: a next page on its way can still have it. */
  private taken = 0;
  /** What you removed or brought back here since the last answer. */
  private gone = new Set<string>();
  private back = new Set<string>();
  /** Under Starred, the list as it was before you unstarred a row: Undo puts it back where it was. */
  private readonly unstarred = new Map<string, LibraryView>();
  /** What you read while an answer was on its way, and up to which change: that answer still calls it new. */
  private readonly seen = new Map<string, number>();

  constructor(o: LibraryStoreOptions) {
    this.client = o.client;
    this.kept = o.kept;
    this.copy = o.kept && new BrowserRows(o.kept);
    this.pageSize = o.pageSize ?? 50;
    this.defer = o.defer;
    this.debounceMs = o.debounceMs ?? 150;
    this.now = o.now ?? Date.now;
    this.state = { ...EMPTY, filters: NO_FILTERS, groupBy: o.groupBy ?? "client" };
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

  private show(view: LibraryView, patch: Partial<LibraryState> = {}): void {
    if (view === this.state.view && !Object.keys(patch).length) return;
    this.set({ view, items: view.items, starred: view.starred, counts: view.counts, next: view.next, ...patch });
  }

  /** The query, with the counts per session where the list shows sessions. */
  private query(cursor?: string, limit?: number) {
    const { filters, groupBy } = this.state;
    const q = toQuery(filters, cursor, limit);
    return hasBoxes(filters, groupBy) && groupBy === "client" ? { ...q, sessions: true } : q;
  }

  /** Changes the filters and fetches again; typing in search waits a moment so each key isn't a request. */
  setFilters(next: LibraryFilters | ((f: LibraryFilters) => LibraryFilters)): void {
    const filters = typeof next === "function" ? next(this.state.filters) : next;
    const typing = filters.q !== this.state.filters.q;
    // Ignore the previous search even during the debounce window.
    if (typing) this.seq++;
    this.unstarred.clear();
    this.resort = true;
    this.sortSince = undefined;
    // The rows stay until the answer comes, but where the last search found its words is not true of this one.
    const view = typing ? forgetFound(this.state.view) : this.state.view;
    const withoutText = (f: LibraryFilters) => JSON.stringify(toQuery({ ...f, q: "" }));
    const textOnly = typing && withoutText(filters) === withoutText(this.state.filters);
    const shown = textOnly ? view : { ...view, starred: [], needing: [], waiting: [] };
    this.show({ ...shown, next: undefined }, { filters, loading: true });
    if (typing) this.schedule();
    else void this.reload();
  }

  setGroupBy(groupBy: GroupBy): void {
    if (groupBy === this.state.groupBy) return;
    this.set({ groupBy });
    this.show(sortView({ ...this.state.view, rest: {}, whole: [] }, this.now()));
    // Only the list by client asks for the counts of its sessions.
    if (this.state.ready && groupBy === "client" && !this.state.view.sessions) this.schedule();
    else void this.fill();
  }

  /** Brings what is loaded up to date. Rows keep their place; new ones wait until `sort`. */
  async reload(): Promise<void> {
    clearTimeout(this.timer);
    const seq = ++this.seq;
    // What you opened before this was asked for, its answer knows.
    this.seen.clear();
    const had = this.resort ? undefined : this.state.view;
    const need = this.state.filters.need;
    if (!had) this.sortSince ??= this.now();
    const settled = new Set(this.gone);
    const keep = this.keeping();
    if (!this.state.loading) this.set({ loading: true });
    try {
      const query = this.query();
      const fresh = await fetchPages(this.client, { query, by: this.state.groupBy, pageSize: this.pageSize, had });
      const missing = had ? unanswered(had, fresh, need) : [];
      const left = await leftLibrary(this.client, missing, this.state.filters.also.includes("archived"));
      if (seq !== this.seq) return;
      const below = this.below(fresh);
      const first = had ? undefined : await within((this.sortSince ?? 0) + BELOW_MS - this.now(), below);
      if (seq !== this.seq) return;
      const v = this.state.view;
      if (had && v.pages.length > had.pages.length) {
        // A page arrived meanwhile: this answer doesn't reach as far down.
        this.set({ loading: false });
        return this.schedule();
      }
      if (had) keepBrought(fresh, had, v);
      fresh.pages = reuseRows(v.items, fresh.pages);
      fresh.starred = first?.starred ?? v.starred;
      fresh.needing = first?.needing ?? v.needing;
      this.resort = false;
      this.sortSince = undefined;
      const { gone, back } = this;
      const open = v.open && !gone.has(v.open.id) ? v.open : undefined;
      let view = had
        ? holdView(v, fresh, { now: this.now(), need, gone: new Set([...gone, ...left]), back, by: this.order() })
        : sortView({ ...EMPTY_VIEW, ...fresh, open, turn: v.turn }, this.now());
      // What was removed while this was asked for can still be in the answer: only the next one forgets it.
      for (const id of settled) gone.delete(id);
      for (const i of fresh.pages) back.delete(i.id);
      for (const [id, until] of this.seen) view = readRow(view, id, until);
      this.seen.clear();
      this.moved++;
      this.show(view, {
        answered: this.state.filters,
        ready: true,
        loading: false,
        error: undefined,
        older: undefined,
        ...(!had && { brought: undefined }),
      });
      if (!first) {
        const { starred, needing } = await below;
        if (seq !== this.seq) return;
        const current = this.state.view;
        if (starred.length || needing.length || current.starred.length || current.needing.length) {
          this.show({ ...addStarred(current, starred), needing });
        }
      }
      keep?.(this.state.view);
      void this.fill();
    } catch (e) {
      if (seq !== this.seq) return;
      this.sortSince = undefined;
      await this.failed(e, seq);
    }
  }

  /** The first page didn't come: the server is too old for the filter, or what is at hand stays with the reason. */
  private async failed(e: unknown, seq: number): Promise<void> {
    const { filters, view } = this.state;
    if (e instanceof OlderServer) {
      this.resort = true;
      return this.show(olderView(view), { answered: filters, loading: false, ready: true, error: undefined, older: true });
    }
    const error = asApiError(e);
    const kept = error.offline ? await this.keptView() : undefined;
    if (seq !== this.seq) return;
    if (kept) this.resort = false;
    this.show(kept ?? this.state.view, { loading: false, ready: true, error, older: undefined });
  }

  private keeping() {
    return isFiltered(this.state.filters) ? undefined : this.copy?.keeping();
  }

  /** Only a cold start needs the saved copy. An empty list can be the result of a deletion. */
  private async keptView(): Promise<LibraryView | undefined> {
    if (this.state.ready || isFiltered(this.state.filters)) return undefined;
    const kept = await this.kept?.load();
    return kept && sortView({ ...EMPTY_VIEW, pages: kept.items, starred: kept.starred, counts: offlineCounts(kept) }, this.now());
  }

  /** The starred rows and those that need you below the pages; when they can't be read, the next reload asks again. */
  private async below(fresh: Fresh): Promise<Pick<Fresh, "starred" | "needing">> {
    const { filters, view } = this.state;
    const [starred, needing] = await Promise.all([
      fetchStarred(this.client, toQuery(filters), fresh, view.starred),
      isFiltered(filters) ? [] : fetchNeeding(this.client, fresh, view.needing),
    ]);
    return { starred: reuseRows(view.starred, starred), needing: reuseRows(view.needing, needing) };
  }

  /** Makes the order new and shows the rows that waited; returns the newest of those. */
  sort(): LibraryItem | undefined {
    const first = toShow(this.state.view, this.order())[0];
    const view = sortView(this.state.view, this.now());
    this.show(first ? revealRow(view, first.id, this.state.groupBy, this.now()) : view, { brought: undefined });
    void this.fill();
    return first;
  }

  /** Show goes to this row: it shows also in a group you folded. Without an id, no more. */
  bring(id?: string): void {
    if (id !== this.state.brought) this.set({ brought: id });
  }

  /** Loads the next page, if there is one and none is loading. */
  async loadMore(): Promise<void> {
    const { filters, loadingMore } = this.state;
    if (!this.state.next || loadingMore) return;
    const { life } = this;
    const keep = this.keeping();
    this.set({ loadingMore: true });
    try {
      while (this.state.next) {
        const { next } = this.state;
        const { taken } = this;
        const page = await askLibrary(this.client, this.query(next, this.pageSize));
        if (life !== this.life) return;
        if (filters !== this.state.filters) break;
        // A refresh needn't interrupt scrolling. Retry only if the boundary moved or we removed a row meanwhile.
        if (next !== this.state.next || taken !== this.taken) continue;
        const items = page.items.filter((i) => !this.gone.has(i.id));
        this.show(addPage(this.state.view, { ...page, items }, this.now()), { loadingMore: false, error: undefined });
        keep?.(this.state.view);
        return void this.fill();
      }
      this.set({ loadingMore: false });
    } catch (e) {
      if (life === this.life) this.set({ loadingMore: false, error: asApiError(e) });
    }
  }

  /** Opens a box to `rows` rows, and fetches those that aren't here yet. */
  async openBox(key: string, rows: number): Promise<void> {
    const { life } = this;
    const { groupBy: by, view: { turn } } = this.state; // prettier-ignore
    this.show(openBox(this.state.view, key, rows));
    const v = this.state.view;
    const have = rowsOfBox(v, key, by, this.now()).length;
    if (key.startsWith("old:") || have >= Math.min(rows, boxTotal(v, key, by))) return;
    try {
      if (await bringRest(this.shown(), key, rows)) this.set({ error: undefined });
    } catch (e) {
      if (life === this.life && turn === this.state.view.turn) this.set({ error: asApiError(e) });
    }
  }

  private shown(): ShownView {
    const { client, now, life } = this;
    return {
      client,
      now,
      by: this.state.groupBy,
      view: () => (life === this.life ? this.state.view : undefined),
      stamp: () => this.moved,
      change: (f) => this.show(f(this.state.view)),
    };
  }

  /** Each session shows its five newest, also those below the pages; an answer on its way asks for them itself, later. */
  private async fill(): Promise<void> {
    if (!hasBoxes(this.state.filters, this.state.groupBy)) return;
    const s = this.shown();
    await fillSessions({ ...s, view: () => (this.state.loading ? undefined : s.view()) });
  }

  /** Closes a box to five rows, or to as many as show the artifact that is open. */
  closeBox(key: string, keep?: string): void {
    this.show(openBox(this.state.view, key, Math.max(BOX_ROWS, rowsFor(this.state.view, key, keep, this.state.groupBy, this.now()))));
  }

  /** Folds or opens an old session, or a CLI's "Older sessions" line. */
  toggleBox(key: string): void {
    this.show(toggleBox(this.state.view, key));
    void this.fill();
  }

  /** Opens the box of the artifact that is open far enough to show its row; a row that isn't loaded is fetched alone. */
  reveal(id = ""): void {
    this.current = id;
    const { view } = this.state;
    const left = view.open && view.open.id !== id;
    this.show(revealRow(left ? { ...view, open: undefined } : view, id, this.state.groupBy, this.now()));
    if (id && !isFiltered(this.state.filters) && !this.has(id)) void this.fetchOpen(id);
  }

  private has(id: string): boolean {
    const { items, waiting, starred, open } = this.state.view;
    return open?.id === id || [...items, ...waiting, ...starred].some((i) => i.id === id);
  }

  private async fetchOpen(id: string): Promise<void> {
    const { life } = this;
    // Without an answer the list is as it was; the next new order or reconnect tries again.
    const row = await fetchRow(this.client, id).catch(() => undefined);
    if (!row || life !== this.life || id !== this.current || this.gone.has(id) || this.has(id)) return;
    this.show({ ...this.state.view, open: { ...row, unread: false } });
  }

  /**
   * Something changed on the server (the live stream): fetch again once things settle. mine: the artifact, when it was
   * written here: it doesn't wait behind the New button. One you removed since stays gone.
   */
  changed(mine?: string): void {
    if (mine && !this.gone.has(mine)) this.back.add(mine);
    this.schedule(this.defer);
  }

  /** You archived or deleted this here: its row goes at once, also under Needs you. */
  removed(id: string): void {
    this.back.delete(id);
    this.gone.add(id);
    this.moved++;
    this.taken++;
    // A list of stars already on its way may still contain the row.
    this.seq++;
    this.show(dropRow(this.state.view, id), { loading: false });
    void this.copy?.removed(id);
    this.schedule();
  }

  /** You added this or brought it back here: its row shows as soon as the server lists it. */
  returned(id: string): void {
    this.gone.delete(id);
    this.back.add(id);
    this.schedule();
  }

  /** You archived (or restored) this here: it leaves the list, or joins it where the filter asks for archived ones. */
  archived(id: string, on: boolean): void {
    if (on === this.state.filters.also.includes("archived")) this.returned(id);
    else this.removed(id);
  }

  /** How the rows are grouped on screen: a search or a filter shows one flat list. */
  private order(): GroupBy {
    return hasBoxes(this.state.filters, this.state.groupBy) ? this.state.groupBy : "none";
  }

  private schedule(defer?: LibraryStoreOptions["defer"]): void {
    clearTimeout(this.timer);
    const reload = () => void this.reload();
    if (defer?.(reload)) return;
    this.timer = setTimeout(() => {
      if (!defer?.(reload)) reload();
    }, this.debounceMs);
  }

  /** Stars or unstars at once, and puts it back if the server says no. */
  async setStar(id: string, on: boolean): Promise<void> {
    const { view: before, filters } = this.state;
    // Under Starred, what you unstar leaves at once.
    const leaves = !on && filters.star;
    // And comes back where it was.
    const returns = on ? this.unstarred.get(id) : undefined;
    const kept = leaves ? before : returns;
    const flip = (v: boolean) => {
      const { counts, view: now } = this.state;
      const listed = kept && filters === this.state.filters ? kept : undefined;
      const view = listed && !v ? dropRow(now, id) : patchRow(listed ? undropRow(now, listed, id) : now, id, { starred: v });
      this.show({ ...view, counts: counts && { ...counts, starred: Math.max(0, counts.starred + (v ? 1 : -1)) } });
    };
    const { open } = before;
    const was = !![...before.items, ...before.starred, ...(open ? [open] : [])].find((i) => i.id === id)?.starred;
    if (was === on) return;
    flip(on);
    if (leaves) {
      this.unstarred.set(id, before);
      this.back.delete(id);
      this.gone.add(id);
      this.moved++;
      this.taken++;
    } else this.gone.delete(id);
    // An answer from before the server knows the star lacks the row: the next one that has it brings it back.
    if (returns) this.back.add(id);
    // A first page asked for before this still has the old star: its answer is dropped and asked for again.
    const stale = this.state.loading;
    if (stale) this.seq++;
    const { life } = this;
    try {
      await this.client.call(on ? "star" : "unstar", { params: { id } });
    } catch (e) {
      if (life === this.life) {
        flip(was);
        this.gone.delete(id);
        if (returns) this.back.delete(id);
      }
      throw asApiError(e);
    } finally {
      if (stale && life === this.life) void this.reload();
    }
  }

  /**
   * You read an artifact: its row loses the new mark now, without waiting for the next reload, and keeps its place.
   * until: read on another device, as it was then; a later change is still new.
   */
  markSeen(id: string, until = Infinity): void {
    if (this.state.loading) this.seen.set(id, Math.max(until, this.seen.get(id) ?? 0));
    this.show(readRow(this.state.view, id, until));
  }

  /** Stops pending work and clears the signed-in account's data, e.g. on sign-out. */
  stop(): void {
    clearTimeout(this.timer);
    this.seq++;
    this.life++;
    this.copy = this.kept && new BrowserRows(this.kept);
    this.current = "";
    this.resort = true;
    this.sortSince = undefined;
    this.gone.clear();
    this.back.clear();
    this.unstarred.clear();
    this.seen.clear();
    this.set({ ...EMPTY, filters: NO_FILTERS, error: undefined });
  }
}
