// The merged library of every source; it keeps what it had when a source can't be reached.
import type { LibraryItem, LibraryQuery } from "@cadenza/app-transport/api";
import { ApiError, type Client } from "@cadenza/app-transport";
import { BOX_ROWS, boxKey } from "./boxKeys.ts";
import { boxPart, boxTotal } from "./boxes.ts";
import { bringRest, fillSessions, type ShownView } from "./bringRest.ts";
import { fetchNeeding, fetchPages, fetchRow, fetchStarred, leftLibrary } from "./fetchView.ts";
import type { GroupBy } from "./filters.ts";
import { EMPTY_FILTER, isFiltering, toLibraryQuery, type LibraryFilter } from "./sourceFilter.ts";
import { OwnChanges } from "./ownChanges.ts";
import type { SourceLibrary } from "./rows.ts";
import { sourceLibrary, type KeptLibraries, type Loaded, type SourceConnection } from "./sourceLibrary.ts";
import { diskRows, savedRows } from "./savedRows.ts";
import { StarTaps, type StarEnd } from "./starTaps.ts";
import {
  addPage,
  dropRow,
  EMPTY_VIEW,
  forgetFound,
  holdView,
  keepBrought,
  openBox,
  patchRow,
  revealRow,
  rowsFor,
  sortView,
  toggleBox,
  unanswered,
  undropRow,
  type LibraryView,
} from "./view.ts";

const DEFAULT_PAGE = 50;

/**
 * How long a pull waits for a source. One request may take longer, and a pull makes several.
 * @internal Exported for its tests.
 */
export const PULL_WAIT_MS = 10_000;

/** What the library screen shows. */
export interface SourcesLibraryState {
  /** Sources the filter keeps, in connection order. */
  libs: SourceLibrary[];
  /** Every loaded source, whatever the filter: Where's choices, so picking one source still offers the others. */
  allLibs: SourceLibrary[];
  loading: boolean;
  refreshing: boolean;
  /** A source gave the last pull no answer, also when a search or a live change has replaced what the pull asked for. */
  pullMissed?: boolean;
  error: string | null;
  filter: LibraryFilter;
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
  /** The view whose next page a source is asked for right now. */
  private readonly loadingMore = new Map<string, string>();
  /** What you removed or brought back on this phone since a source's last answer, as "<source>/<artifact>". */
  private readonly gone = new Set<string>();
  private readonly back = new Set<string>();
  /** Sources whose next answer makes the order new, also when a quiet reload replaces the one that asked. */
  private readonly resort = new Set<string>();
  /** Goes up when a source's rows change under a request for more of a box: that answer is asked for again. */
  private readonly changed = new Map<string, number>();
  /** What you starred or read, for answers that don't know it yet. */
  private readonly own = new OwnChanges();
  private readonly taps = new StarTaps();
  private groupBy: GroupBy = "client";
  /** The Group by the screen asked for; undefined until it has. Kept here because the library screen comes and goes. */
  grouping: GroupBy | undefined;
  private gen = 0;
  private state: SourcesLibraryState = { libs: [], allLibs: [], loading: false, refreshing: false, error: null, filter: EMPTY_FILTER };

  constructor(opts: SourcesLibraryStoreOptions) {
    this.conns = opts.connections.map((c) => ({ ...c }));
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

  /** Applies a filter and reloads every source's first page, in a new order. */
  async setFilter(f: LibraryFilter): Promise<void> {
    // The rows stay until the answers come, but where the last search found its words is not true of this one.
    if (f.q !== this.state.filter.q) for (const id of this.loaded.keys()) this.change(id, forgetFound);
    this.set({ filter: f, loading: true, error: null });
    await this.reloadAll(true);
  }

  /** Reloads everything and makes the order new (pull to refresh). */
  async refresh(): Promise<void> {
    this.set({ refreshing: true, error: null });
    const answered = await this.reloadAll(true, (c, gen) => this.pull(c, gen));
    this.set({ refreshing: false, pullMissed: !answered });
  }

  /** The server said what it is: only the word beside the source's name changes. */
  setMode(id: string, mode: string): void {
    const conn = this.conns.find((c) => c.source.id === id);
    if (!conn || conn.mode === mode) return;
    conn.mode = mode;
    this.publish();
  }

  /** Follows Group by, which makes the order new. */
  setGroupBy(by: GroupBy): void {
    this.grouping = by;
    if (by === this.groupBy) return;
    this.groupBy = by;
    for (const [id, l] of this.loaded) this.loaded.set(id, { ...l, view: { ...l.view, rest: {}, whole: [] } });
    this.sort();
    // Only the list by client asks for the counts of its sessions.
    if (by === "client" && [...this.loaded.values()].some((l) => l.lastOk && !l.view.sessions)) void this.reloadAll();
  }

  /** Makes the order new, without asking the servers. */
  sort(): void {
    for (const [id, l] of this.loaded) this.loaded.set(id, { ...l, view: sortView(l.view, this.now()) });
    this.publish();
    for (const id of this.loaded.keys()) this.fill(id);
  }

  /** The New button: shows the rows that waited, in a new order, and names the newest of them. */
  showNew(): { source: string; id: string } | undefined {
    const waiting = this.state.libs.flatMap((l) => (l.view?.waiting ?? []).map((item) => ({ source: l.source.id, item })));
    const first = waiting.sort((a, b) => b.item.updated_at - a.item.updated_at)[0];
    this.sort();
    return first && { source: first.source, id: first.item.id };
  }

  private change(id: string, f: (v: LibraryView) => LibraryView): void {
    const had = this.loaded.get(id);
    if (!had) return;
    const view = f(had.view);
    if (view === had.view) return;
    this.loaded.set(id, { ...had, view });
    this.publish();
  }

  /** Shows five more of a box, and fetches those that aren't here yet. */
  async showMore(id: string, box: string): Promise<void> {
    const conn = this.conns.find((c) => c.source.id === id);
    const had = this.loaded.get(id);
    if (!had) return;
    const v = had.view;
    const older = box.startsWith("old:");
    const by = this.groupBy;
    const rows = v.items.filter((i) => boxKey(i, by) === box && !i.starred);
    const open = older ? (v.opened[box] ?? 0) : boxPart(rows, v.opened[box]).shown.length;
    const want = open + BOX_ROWS;
    this.change(id, (x) => openBox(x, box, want));
    // Out of reach, only a box whose last try failed can be tried again.
    const client = had.reachable || v.missed[box] ? conn?.client : undefined;
    const total = boxTotal(v, box, by);
    if (older || !client || rows.length >= Math.min(want, total)) return;
    try {
      if (!(await bringRest(this.shown(id, client), box, want))) return;
      if (this.state.error) this.set({ error: null });
      if (!had.reachable) void this.reload(id);
    } catch (err) {
      const cur = this.loaded.get(id);
      if (!cur || cur.view.turn !== v.turn) return;
      this.failed(id, { ...cur, view: { ...cur.view, missed: { ...cur.view.missed, [box]: total } } }, err);
    }
  }

  private shown(id: string, client: Client): ShownView {
    const view = () => this.loaded.get(id)?.view;
    return { client, by: this.groupBy, now: this.now, view, stamp: () => this.changed.get(id), change: (f) => this.change(id, f) };
  }

  /** Each session shows its five newest, also those below the pages; an answer on its way asks for them itself, later. */
  private fill(id: string): void {
    const client = this.conns.find((c) => c.source.id === id)?.client;
    const l = this.loaded.get(id);
    if (!client || !l?.reachable || l.fromKept || isFiltering(this.state.filter)) return;
    const s = this.shown(id, client);
    void fillSessions({ ...s, view: () => (this.own.awaits(id) ? undefined : s.view()) });
  }

  /** Closes a box to five rows, or to as many as show the artifact that is open (`keep`). */
  showFewer(id: string, box: string, keep?: string): void {
    this.change(id, (v) => openBox(v, box, Math.max(BOX_ROWS, rowsFor(v, box, keep, this.groupBy))));
  }

  /** Folds or opens an old session, or a CLI's "Older sessions" line. */
  toggleBox(id: string, box: string): void {
    this.change(id, (v) => toggleBox(v, box));
    this.fill(id);
  }

  /** Opens the box of the artifact that is open far enough to show its row; a row that isn't loaded is fetched alone. */
  reveal(id: string, artifactId: string): void {
    this.change(id, (v) => revealRow(v, artifactId, this.groupBy));
    const l = this.loaded.get(id);
    if (l?.reachable && !l.fromKept && !isFiltering(this.state.filter)) void this.fetchOpen(id, artifactId, l.view);
  }

  private async fetchOpen(id: string, artifactId: string, v: LibraryView): Promise<void> {
    const client = this.conns.find((c) => c.source.id === id)?.client;
    const here = (x: LibraryView) => x.open?.id === artifactId || [...x.items, ...x.waiting, ...x.starred].some((i) => i.id === artifactId);
    if (!client || here(v)) return;
    const { filter } = this.state;
    // Without an answer the list is as it was; the next new order or reconnect tries again.
    const open = await fetchRow(client, artifactId).catch(() => undefined);
    if (!open || filter !== this.state.filter || this.gone.has(`${id}/${artifactId}`)) return;
    this.change(id, (x) => (here(x) ? x : { ...x, open }));
  }

  /** You archived or deleted this on this phone: its row goes at once, also under Needs you. */
  removed(id: string, artifactId: string): void {
    this.back.delete(`${id}/${artifactId}`);
    this.gone.add(`${id}/${artifactId}`);
    this.moved(id);
    this.change(id, (v) => dropRow(v, artifactId));
    void this.reload(id);
  }

  /** You added this or brought it back on this phone: its row shows as soon as the server lists it. */
  returned(id: string, artifactId: string): void {
    this.gone.delete(`${id}/${artifactId}`);
    this.back.add(`${id}/${artifactId}`);
    void this.reload(id);
  }

  private moved(id: string): void {
    this.changed.set(id, (this.changed.get(id) ?? 0) + 1);
  }

  /** The query a source gets, with the counts per session where the list shows sessions. */
  private asked(query: LibraryQuery): LibraryQuery {
    return this.groupBy === "client" && !isFiltering(this.state.filter) ? { ...query, sessions: true } : query;
  }

  /** Loads a source's next page, if it has one and it isn't on its way. A second answer could set the list back. */
  async loadMore(id: string): Promise<void> {
    const conn = this.conns.find((c) => c.source.id === id);
    const had = this.loaded.get(id);
    const query = conn && toLibraryQuery(this.state.filter, id);
    const queryKey = query ? JSON.stringify(query) : "";
    const cursor = had?.view.next;
    if (!conn?.client || !had || !cursor || !query || had.query !== queryKey) return;
    const gen = this.gen;
    const asking = `${gen} ${queryKey}`;
    if (this.loadingMore.get(id) === asking) return;
    this.loadingMore.set(id, asking);
    try {
      const page = await conn.client.call("library", { query: { ...this.asked(query), limit: this.pageSize, cursor } });
      if (gen !== this.gen) return;
      const cur = this.loaded.get(id);
      if (!cur || cur.query !== queryKey) return;
      const view = addPage(cur.view, page, this.now());
      this.moreVersion.set(id, (this.moreVersion.get(id) ?? 0) + 1);
      this.loaded.set(id, { ...cur, view });
      if (queryKey === PLAIN) this.keep(id, { ...cur, view }, cur.lastOk ?? this.now());
      this.publish();
      this.fill(id);
    } catch (err) {
      if (gen !== this.gen) return;
      this.failed(id, this.loaded.get(id) ?? had, err);
    } finally {
      if (this.loadingMore.get(id) === asking) this.loadingMore.delete(id);
    }
  }

  /** Stars or unstars an artifact at once, and puts it back if the server refuses. The last of several quick taps counts. */
  async star(id: string, artifactId: string, on: boolean): Promise<StarEnd> {
    const conn = this.conns.find((c) => c.source.id === id);
    if (!conn?.client || !this.loaded.has(id)) return { failed: undefined };
    const key = `${id}/${artifactId}`;
    const { filter } = this.state;
    const was = this.loaded.get(id)?.view;
    // Under Starred, what you unstar leaves at once.
    const leaves = !on && filter.star;
    const answered = this.taps.tap(key, on);
    this.own.starring(id, artifactId, on);
    if (leaves) this.gone.add(key);
    else this.gone.delete(key);
    if (leaves) this.moved(id);
    this.change(id, (v) => (leaves ? dropRow(v, artifactId) : patchRow(v, artifactId, { starred: on })));
    const failed = await conn.client.call(on ? "star" : "unstar", { params: { id: artifactId } }).then(
      () => undefined,
      (err: unknown) => ({ failed: err }),
    );
    const now = answered(!failed);
    if (failed && now.on) this.gone.delete(key);
    const back = failed && leaves && now.on && was && filter === this.state.filter;
    if (back) this.change(id, (v) => undropRow(v, was, artifactId));
    else if (failed || now.replaced) this.change(id, (v) => patchRow(v, artifactId, { starred: now.on }));
    if (failed && !now.replaced) this.own.refused(id, artifactId);
    if (now.settled) this.own.starred(id, artifactId);
    if (now.replaced) return "replaced";
    if (failed) this.set({ error: errorText(failed.failed) });
    return failed ?? "taken";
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
    const read = (v: LibraryView) => (shows(v) ? patchRow(v, artifactId, { unread: false }) : v);
    const whole = this.whole.get(id);
    if (whole) this.whole.set(id, { ...whole, view: read(whole.view) });
    this.change(id, read);
    this.own.read(id, artifactId);
  }

  /**
   * Quietly brings one source (or every source) up to date: rows keep their place, new ones wait for the New button.
   * mine: an artifact written on this phone, which doesn't wait. One you removed since stays gone.
   */
  async reload(id?: string, mine?: string): Promise<void> {
    if (id === undefined) return void (await this.reloadAll());
    if (mine && !this.gone.has(`${id}/${mine}`)) this.back.add(`${id}/${mine}`);
    const conn = this.conns.find((c) => c.source.id === id);
    if (conn) await this.loadFirst(conn, this.gen);
  }

  /** Whether every source answered. */
  private async reloadAll(sort = false, load = (c: SourceConnection, gen: number) => this.loadFirst(c, gen)): Promise<boolean> {
    const gen = ++this.gen;
    if (sort) for (const c of this.conns) this.resort.add(c.source.id);
    try {
      return (await Promise.all(this.conns.map((c) => load(c, gen)))).every(Boolean);
    } finally {
      // Only the newest load ends it: the answers of a replaced one were dropped, so the library is still unknown.
      if (gen === this.gen) this.set({ loading: false });
    }
  }

  /** Loads a source, but waits only so long: then it counts as out of reach. An answer that comes later still shows. */
  private async pull(conn: SourceConnection, gen: number): Promise<boolean> {
    const id = conn.source.id;
    const asks = (this.reloadSeq.get(id) ?? 0) + 1;
    let timer: ReturnType<typeof setTimeout> | undefined;
    const late = new Promise<false>((done) => {
      timer = setTimeout(() => {
        done(false);
        const query = toLibraryQuery(this.state.filter, id);
        const current = () => gen === this.gen && (this.reloadSeq.get(id) ?? 0) <= asks;
        if (current())
          void this.notLoaded(id, query ? JSON.stringify(query) : "", new ApiError("offline", "The source gave no answer", 0), current);
      }, PULL_WAIT_MS);
    });
    try {
      return await Promise.race([this.loadFirst(conn, gen), late]);
    } finally {
      clearTimeout(timer);
    }
  }

  /** Whether the server answered, also when a newer request has replaced this one. */
  private async loadFirst(conn: SourceConnection, gen: number): Promise<boolean> {
    const id = conn.source.id;
    const had = this.loaded.get(id);
    const query = toLibraryQuery(this.state.filter, id);
    const queryKey = query ? JSON.stringify(query) : "";
    if (had?.query === PLAIN && had.signedIn) this.whole.set(id, had);
    if (!conn.client) {
      this.whole.delete(id);
      this.loaded.set(id, { view: EMPTY_VIEW, machines: [], signedIn: false, reachable: true, query: queryKey });
    }
    if (!conn.client || !query) {
      this.publish();
      return true;
    }
    if (this.kept && !had && queryKey === PLAIN) await this.showKept(this.kept, id, gen);
    const seq = (this.reloadSeq.get(id) ?? 0) + 1;
    this.reloadSeq.set(id, seq);
    const beforeMore = this.moreVersion.get(id) ?? 0;
    const same = had?.query === queryKey ? had : undefined;
    const settled = new Set(this.gone);
    this.own.asked(id);
    try {
      // Asks as far down as the person already loaded, when it is the same view.
      const [fresh, machines] = await Promise.all([
        fetchPages(conn.client, { query: this.asked(query), by: this.groupBy, pageSize: this.pageSize, had: same?.view }),
        conn.client.call("machines"),
      ]);
      fresh.starred = await fetchStarred(conn.client, query, fresh, same?.view.starred);
      if (!isFiltering(this.state.filter)) fresh.needing = await fetchNeeding(conn.client, fresh, same?.view.needing);
      const { need, also } = this.state.filter;
      const missing = same ? unanswered(same.view, fresh, need) : [];
      const left = await leftLibrary(conn.client, missing, also.includes("archived"));
      if (gen !== this.gen || seq !== this.reloadSeq.get(id)) return true;
      const now = this.loaded.get(id);
      const current = now?.query === queryKey ? now : undefined;
      const sort = this.resort.delete(id);
      if (current && (this.moreVersion.get(id) ?? 0) !== beforeMore && current.view.pages.length > fresh.pages.length) {
        // A page arrived while this reload was in flight; don't shrink the list.
        if (sort) this.change(id, (v) => sortView(v, this.now()));
        return true;
      }
      if (current) keepBrought(fresh, same?.view, current.view);
      const at = this.now();
      const by = isFiltering(this.state.filter) ? "none" : this.groupBy;
      const hold = !!current && !current.fromKept && !sort;
      const mine = (set: Set<string>) => new Set([...set].filter((k) => k.startsWith(`${id}/`)).map((k) => k.slice(id.length + 1)));
      const gone = new Set([...mine(this.gone), ...left]);
      const open = current?.view.open && !gone.has(current.view.open.id) ? current.view.open : undefined;
      const view = this.own.on(
        id,
        hold
          ? holdView(current.view, fresh, { now: at, need, gone, back: mine(this.back), by })
          : sortView({ ...EMPTY_VIEW, ...fresh, open, turn: now?.view.turn ?? 0 }, at),
      );
      // What was removed while this was asked for can still be in the answer: only the next one forgets it.
      for (const key of settled) if (key.startsWith(`${id}/`)) this.gone.delete(key);
      for (const i of fresh.pages) this.back.delete(`${id}/${i.id}`);
      const next: Loaded = { view, machines: machines.machines, signedIn: true, reachable: true, lastOk: at, query: queryKey };
      this.loaded.set(id, next);
      this.moved(id);
      if (queryKey === PLAIN) this.keep(id, next, at);
      this.publish();
      return true;
    } catch (err) {
      const answered = err instanceof ApiError && err.unauthorized;
      const current = () => gen === this.gen && seq === this.reloadSeq.get(id);
      if (current()) await this.notLoaded(id, queryKey, err, current);
      return answered;
    } finally {
      this.own.answered(id);
      this.fill(id);
    }
  }

  /** A source gave no library: what is at hand stays, unless something newer was asked meanwhile. */
  private async notLoaded(id: string, query: string, err: unknown, current: () => boolean): Promise<void> {
    // A pull that failed is over: the next quiet reload holds the order.
    this.resort.delete(id);
    const shown = this.loaded.get(id);
    // The rows on screen answer another filter: the saved library answers this one.
    const other = err instanceof ApiError && err.offline && shown?.query !== query;
    const base = other ? await this.fromSaved(id, shown, query) : shown;
    if (current()) this.failed(id, base, err);
  }

  /** What the current filter keeps of the saved library, or of the rows at hand when none is saved. */
  private async fromSaved(id: string, had: Loaded | undefined, query: string): Promise<Loaded | undefined> {
    const whole = had?.query === PLAIN ? had : this.whole.get(id);
    const kept = whole ? undefined : await this.kept?.load(id).catch(() => undefined);
    const rows = whole ?? (kept ? { ...diskRows(kept, this.now()), lastOk: kept.at } : had);
    return rows && savedRows(rows, this.state.filter, { query, plain: query === PLAIN, now: this.now() });
  }

  private keep(id: string, l: Loaded, at: number): void {
    const { pages, starred, counts } = l.view;
    void this.kept?.save(id, { items: pages, starred, counts, machines: l.machines, at }).catch(() => undefined);
  }

  /** Shows what was kept from the last run until the server answers; it stays, marked as saved, when the server can't be reached. */
  private async showKept(from: KeptLibraries, id: string, gen: number): Promise<void> {
    const kept = await from.load(id).catch(() => undefined);
    if (!kept || gen !== this.gen || this.loaded.has(id)) return;
    this.loaded.set(id, { ...diskRows(kept, this.now()), signedIn: true, reachable: true, lastOk: kept.at, fromKept: true, query: PLAIN });
    this.publish();
  }

  private failed(id: string, had: Loaded | undefined, err: unknown): void {
    const base: Loaded = had ?? { view: EMPTY_VIEW, machines: [], signedIn: true, reachable: true, query: "" };
    if (err instanceof ApiError && err.unauthorized) {
      this.whole.delete(id);
      this.loaded.set(id, { view: EMPTY_VIEW, machines: [], signedIn: false, reachable: base.reachable, query: base.query });
    } else if (err instanceof ApiError && err.offline) {
      this.loaded.set(id, { ...base, reachable: false });
    } else {
      // Rows kept from an earlier run are not today's: they show as saved until the server gives the library.
      if (base.fromKept) this.loaded.set(id, { ...base, reachable: false });
      this.state = { ...this.state, error: errorText(err) };
    }
    this.publish();
  }

  private publish(): void {
    const libs: SourceLibrary[] = [];
    const allLibs: SourceLibrary[] = [];
    for (const c of this.conns) {
      const l = this.loaded.get(c.source.id);
      if (!l) continue;
      const lib = sourceLibrary(c, l, this.now());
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
