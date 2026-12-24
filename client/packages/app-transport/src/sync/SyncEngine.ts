import type { Event as ChangeEvent, ThreadView } from "../api.gen.ts";
import { ApiError } from "../client.ts";
import { ChangeFeed } from "./changeFeed.ts";
import { newestChange, readChanges } from "./eventLog.ts";
import { listenToStream } from "./eventStream.ts";
import { RefreshQueue, type RefreshResult } from "./refreshQueue.ts";
import { deleteSavedCopy, loadSavedCopy, writeSavedCopy } from "./savedCopy.ts";
import { ThreadRefresh, isStopError, withoutUnavailable } from "./threadRefresh.ts";
import type { EventSourceFactory, EventSourceLike, SyncOptions, SyncState } from "./types.ts";

const MAX_SSE_ERRORS = 3;
const MAX_BACKOFF_MS = 60_000;

const EMPTY: SyncState = { ready: false, fromCache: false, inbox: [], threads: {}, unavailable: {}, cursor: 0, connection: "connecting" };

/** Keeps the inbox and open threads current: the saved copy at once, then the change log, live or by polling. */
export class SyncEngine {
  private o: Required<Omit<SyncOptions, "eventSource" | "onEvent" | "onResync">> & Pick<SyncOptions, "eventSource">;
  private state: SyncState = EMPTY;
  /** Cached thread ids, most recently opened first. */
  private order: string[] = [];
  private listeners = new Set<(s: SyncState) => void>();
  private changes: ChangeFeed;
  private es: EventSourceLike | null = null;
  private sseErrors = 0;
  private queue: RefreshQueue;
  private threads: ThreadRefresh;
  private pollTimer: ReturnType<typeof setTimeout> | null = null;
  private backoff = 0;
  private running = false;
  private persistTimer: ReturnType<typeof setTimeout> | null = null;
  /** The last change number whose refreshes all succeeded; this is what the saved copy keeps. */
  private checkpoint = 0;
  private reloading = 0;
  /** Bumped by start/stop/reset so responses from a previous run are ignored. */
  private epoch = 0;
  /** Latest request number per inbox/thread, so an older answer can't overwrite a newer one. */
  private nextRequest = 0;
  private inboxGeneration = 0;
  private threadGeneration = new Map<string, number>();
  private saving: Promise<void> | null = null;
  /** How many starts are still reading the saved copy; nothing is written meanwhile, or it would replace what is being read. */
  private reading = 0;
  /** Bumped by clear(), so responses from the previous session are ignored. */
  private gen = 0;
  /** True once this run has loaded everything from the server: a later full reload means changes were missed. */
  private loaded = false;

  constructor(opts: SyncOptions) {
    this.changes = new ChangeFeed(opts);
    // An option passed as undefined keeps its default: setTimeout(poll, undefined) would poll without pause.
    this.o = {
      ...opts,
      pollMs: opts.pollMs ?? 5000,
      debounceMs: opts.debounceMs ?? 150,
      maxCachedThreads: opts.maxCachedThreads ?? 30,
    };
    this.queue = new RefreshQueue(
      this.o.debounceMs,
      () => this.running,
      () => {
        this.settle();
        this.persist();
      },
    );
    this.threads = new ThreadRefresh({
      client: this.o.client,
      queue: this.queue,
      maxCachedThreads: this.o.maxCachedThreads,
      getState: () => this.state,
      getOrder: () => this.order,
      setOrder: (order) => {
        this.order = order;
      },
      beginRequest: (id) => {
        const epoch = this.epoch;
        const generation = ++this.nextRequest;
        this.threadGeneration.set(id, generation);
        return { epoch, generation, session: this.gen };
      },
      isCurrent: (id, req) => req.epoch === this.epoch && this.threadGeneration.get(id) === req.generation,
      isSameSession: (req) => req.session === this.gen,
      invalidateThread: (id) => {
        this.threadGeneration.set(id, ++this.nextRequest);
      },
      touch: (id) => this.touch(id),
      set: (patch) => this.set(patch),
      fail: (err) => this.fail(err),
      settle: () => this.settle(),
      persist: () => this.persist(),
      flushPersist: () => this.flushPersist(),
    });
  }

  getState = (): SyncState => this.state;

  subscribe = (fn: (s: SyncState) => void): (() => void) => {
    this.listeners.add(fn);
    return () => this.listeners.delete(fn);
  };

  /** Calls fn with every change, and with none after catching up without them (see onResync). Returns how to stop. */
  onChange = (fn: (e?: ChangeEvent) => void): (() => void) => this.changes.add(fn);

  /** Loads the saved copy, then connects. Resolves once the saved copy is shown. */
  async start(): Promise<void> {
    if (this.running) return;
    this.running = true;
    const gen = this.gen;
    this.epoch++;
    this.loaded = false;
    this.queue.clear();
    this.threadGeneration.clear();
    this.inboxGeneration = 0;
    this.reading++;
    const saved = await loadSavedCopy(this.o.storage);
    this.reading--;
    if (gen !== this.gen) return;
    if (saved) {
      // A thread opened meanwhile (a tapped notification) may have its answer already: the older copy must not
      // undo it, or its screen waits forever.
      const { threads, unavailable } = this.state;
      const copied = Object.entries(saved.threads).filter(([id]) => !unavailable[id]);
      this.order = [...new Set([...this.order, ...(saved.order ?? [])])].filter((id) => !unavailable[id]);
      this.checkpoint = saved.cursor;
      this.set({
        ready: true,
        fromCache: true,
        inbox: saved.inbox,
        threads: { ...Object.fromEntries(copied), ...threads },
        unavailable,
        cursor: saved.cursor,
      });
    } else {
      this.checkpoint = 0;
      this.set({ cursor: 0 });
    }
    this.connect();
  }

  /** Stops following changes, flushing any pending save. The saved copy stays. */
  stop(): void {
    this.running = false;
    this.closeStream();
    this.stopPollTimer();
    this.queue.cancel();
    this.epoch++;
    if (this.persistTimer) this.flushPersist();
  }

  /** Drops the saved copy, e.g. on logout. */
  async clear(): Promise<void> {
    this.stop();
    this.gen++;
    this.queue.clear();
    this.order = [];
    this.threadGeneration.clear();
    this.inboxGeneration = 0;
    this.checkpoint = 0;
    this.state = EMPTY;
    if (this.persistTimer) {
      clearTimeout(this.persistTimer);
      this.persistTimer = null;
    }
    await this.saving;
    await deleteSavedCopy(this.o.storage);
    this.emit();
  }

  /** Reconnects now, e.g. when the device comes back online. */
  reconnect(): void {
    if (!this.running) return;
    this.closeStream();
    this.stopPollTimer();
    this.backoff = 0;
    this.connect();
  }

  /** A thread from the saved copy (if any) and a fresh copy from the server. */
  async openThread(id: string): Promise<ThreadView> {
    const cached = this.state.threads[id];
    if (cached) {
      this.touch(id);
      void this.refreshThread(id).catch(() => undefined);
      return cached;
    }
    return this.refreshThread(id);
  }

  async refreshThread(id: string): Promise<ThreadView> {
    const { view, error } = await this.threads.fetch(id);
    if (view) return view;
    throw error ?? new Error(`thread ${id} could not be refreshed`);
  }

  /** Fetches the inbox now; true when it arrived. */
  async refreshInbox(): Promise<boolean> {
    return (await this.refreshInboxQueued()) === "ok";
  }

  private async refreshInboxQueued(): Promise<RefreshResult> {
    const result = await this.fetchInbox();
    if (result === "ok") {
      this.queue.resolve("inbox");
      this.settle();
      this.persist();
    }
    return result;
  }

  private async fetchInbox(): Promise<RefreshResult> {
    const epoch = this.epoch;
    const generation = ++this.nextRequest;
    this.inboxGeneration = generation;
    try {
      const { threads } = await this.o.client.call("threads");
      if (epoch !== this.epoch || this.inboxGeneration !== generation) return "stale";
      const back = threads.map((t) => t.id).filter((id) => this.state.unavailable[id]);
      const unavailable = withoutUnavailable(this.state.unavailable, back);
      // A screen may still show one of these as gone: it needs the thread, not only its place in the list.
      for (const id of back) this.scheduleThread(id);
      this.set({ inbox: threads, ready: true, fromCache: false, error: undefined, unavailable });
      this.settle();
      this.persist();
      return "ok";
    } catch (err) {
      if (epoch !== this.epoch || this.inboxGeneration !== generation) return "stale";
      this.fail(err);
      return isStopError(err) ? "stop" : "retry";
    }
  }

  /** Shows a thread as read at once and tells the server; its answer comes with the next refresh. */
  async markRead(id: string): Promise<void> {
    const gen = this.gen;
    const clear = <T extends { unread?: boolean }>(t: T): T => (t.unread ? { ...t, unread: false } : t);
    const view = this.state.threads[id];
    this.set({
      inbox: this.state.inbox.map((t) => (t.id === id ? clear(t) : t)),
      threads: view ? { ...this.state.threads, [id]: { ...view, thread: clear(view.thread) } } : this.state.threads,
    });
    this.persist();
    try {
      await this.o.client.call("thread-read", { params: { id } });
    } catch (err) {
      if (gen === this.gen) this.fail(err);
    }
  }

  private connect(): void {
    if (!this.running) return;
    if (this.o.eventSource) this.openStream(this.o.eventSource);
    else this.startPolling();
  }

  private openStream(factory: EventSourceFactory): void {
    this.set({ connection: this.state.connection === "live" ? "live" : "connecting" });
    const gen = this.gen;
    const c = this.state.cursor;
    const url = this.o.client.url("events-stream", undefined, c > 0 ? { after: c } : undefined);
    let es: EventSourceLike;
    try {
      es = factory(url);
    } catch {
      this.startPolling();
      return;
    }
    this.es = es;
    listenToStream(es, {
      alive: () => {
        if (gen !== this.gen || !this.running) return;
        this.sseErrors = 0;
        if (this.state.connection !== "live") this.set({ connection: "live" });
      },
      opened: () => {
        if (gen !== this.gen || !this.running) return;
        this.queue.schedule("inbox", () => this.catchUp());
      },
      change: (e) => {
        if (gen !== this.gen || !this.running) return;
        this.apply([e]);
      },
      reset: () => {
        if (gen !== this.gen || !this.running) return;
        this.closeStream();
        void this.reset().then(() => this.connect());
      },
      error: (closedForGood) => {
        if (gen !== this.gen || !this.running) return;
        this.sseErrors++;
        // EventSource retries by itself (sending Last-Event-ID); give up after a few failures in a row,
        // or when it closed for good (e.g. 401), and poll instead.
        if (closedForGood || this.sseErrors >= MAX_SSE_ERRORS) {
          this.closeStream();
          this.startPolling();
        }
      },
    });
  }

  private closeStream(): void {
    if (this.es) {
      this.es.onerror = null;
      this.es.close();
      this.es = null;
    }
  }

  private stopPollTimer(): void {
    if (this.pollTimer) clearTimeout(this.pollTimer);
    this.pollTimer = null;
  }

  private startPolling(): void {
    if (!this.running) return;
    this.stopPollTimer();
    void this.poll();
  }

  private async poll(): Promise<void> {
    if (!this.running) return;
    let epoch = this.epoch;
    const active = () => this.running && epoch === this.epoch;
    let ok = true;
    try {
      if (this.state.cursor === 0) {
        const newest = await newestChange(this.o.client);
        if (!active()) return;
        // Until the inbox and cached threads have loaded, the cursor and checkpoint stay where they were.
        const init = await this.reloadAll();
        if (!active()) return;
        if (init === "stop") return;
        ok = init === "ok";
        if (ok) {
          this.set({ cursor: newest });
          // An empty change log has nothing to miss: stay quiet until its first change.
          this.caughtUp(newest > 0);
        }
      } else {
        const outcome = await readChanges(
          this.o.client,
          () => this.state.cursor,
          (events, last) => {
            if (!active()) return;
            if (events.length) this.apply(events);
            if (last > this.state.cursor) this.set({ cursor: last });
          },
        );
        if (!active()) return;
        if (outcome === "reset") {
          await this.reset();
          if (!this.running) return;
          epoch = this.epoch;
        }
      }
    } catch (err) {
      if (!active()) return;
      this.fail(err);
      if (err instanceof ApiError && err.unauthorized) return; // the app shows the login screen
      ok = false;
    }
    if (ok) {
      this.backoff = 0;
      this.set({ connection: "polling", error: undefined });
      this.settle();
      this.persist();
    } else {
      this.backoff = Math.min(this.backoff ? this.backoff * 2 : this.o.pollMs * 2, MAX_BACKOFF_MS);
    }
    if (!this.running || epoch !== this.epoch) return;
    this.pollTimer = setTimeout(() => void this.poll(), this.backoff || this.o.pollMs);
  }

  private apply(events: ChangeEvent[]): void {
    let cursor = this.state.cursor;
    const invalidate = this.state.ready;
    for (const e of events) {
      if (e.seq > cursor) cursor = e.seq;
      this.changes.change(e);
      // One found gone may be back (its delete was undone), with a screen still open on it.
      if (e.thread && (this.state.threads[e.thread] || this.state.unavailable[e.thread])) {
        // Invalidate any refresh that started before this change arrived.
        if (invalidate) this.threadGeneration.set(e.thread, ++this.nextRequest);
        this.scheduleThread(e.thread);
      }
    }
    if (cursor !== this.state.cursor) this.set({ cursor });
    if (invalidate) this.inboxGeneration = ++this.nextRequest;
    this.queue.schedule("inbox", () => this.refreshInboxQueued());
    this.persist();
  }

  /** Reads a thread again soon, and after a failure until it arrives; several asks at once make one read. */
  scheduleThread(id: string): void {
    this.queue.schedule(`thread:${id}`, () => this.threads.fetch(id).then((out) => out.result));
  }

  /** Advances the saved cursor only after initialization and once no refresh is owed. */
  private settle(): void {
    if (this.state.ready && this.queue.isEmpty && this.reloading === 0) this.checkpoint = this.state.cursor;
  }

  /** Too far behind: forget the cursor and reload everything. */
  private async reset(): Promise<void> {
    this.loaded = true;
    this.epoch++;
    this.queue.clear();
    this.threadGeneration.clear();
    this.inboxGeneration = 0;
    this.set({ cursor: 0 });
    if (!this.o.eventSource) return; // polling finds the newest number itself
    await this.catchUp();
  }

  /** Reloads everything after the stream opened, reopened or could not replay what was missed. */
  private async catchUp(): Promise<RefreshResult> {
    const result = await this.reloadAll();
    if (result === "ok") this.caughtUp(true);
    return result;
  }

  /**
   * Everything was reloaded without reading the changes one by one, so onEvent never fired for them.
   * The first load of a run needs no telling: the screens load themselves.
   */
  private caughtUp(tell: boolean): void {
    if (this.loaded && tell) this.changes.resync();
    this.loaded = true;
  }

  private async reloadAll(): Promise<RefreshResult> {
    this.reloading++;
    let result: RefreshResult = "retry";
    try {
      const inbox = await this.fetchInbox();
      if (inbox === "stop") return (result = "stop");
      if (inbox !== "ok") return (result = "retry");
      const results = await Promise.all(this.order.map((id) => this.threads.fetch(id).then((out) => out.result)));
      if (results.includes("stop")) return (result = "stop");
      result = results.every((r) => r === "ok") ? "ok" : "retry";
      return result;
    } finally {
      this.reloading--;
      if (result === "ok") this.settle();
    }
  }

  private touch(id: string): void {
    this.order = [id, ...this.order.filter((x) => x !== id)];
  }

  private fail(err: unknown): void {
    if (err instanceof ApiError) {
      this.set({ error: err, connection: err.offline ? "offline" : this.state.connection });
    }
  }

  private writeCopy(): void {
    if (this.reading > 0) return;
    const s = this.state;
    const saving = writeSavedCopy(this.o.storage, {
      v: 1,
      inbox: s.inbox,
      threads: s.threads,
      order: this.order,
      cursor: this.checkpoint,
    });
    this.saving = saving;
    void saving.finally(() => {
      if (this.saving === saving) this.saving = null;
    });
  }

  private persist(): void {
    if (this.persistTimer) return;
    const gen = this.gen;
    this.persistTimer = setTimeout(() => {
      this.persistTimer = null;
      if (gen !== this.gen) return;
      this.writeCopy();
    }, 0);
  }

  private flushPersist(): void {
    if (this.persistTimer) {
      clearTimeout(this.persistTimer);
      this.persistTimer = null;
    }
    this.writeCopy();
  }

  private set(patch: Partial<SyncState>): void {
    this.state = { ...this.state, ...patch };
    this.emit();
  }

  private emit(): void {
    for (const fn of this.listeners) fn(this.state);
  }
}
