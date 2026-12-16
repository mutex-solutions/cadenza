/** The sync engine: keeps the inbox and recently opened threads current and saved for offline use. */
import type { Event as ChangeEvent, ThreadView } from "../api.gen.ts";
import { ApiError } from "../client.ts";
import { newestChange, readChanges } from "./eventLog.ts";
import { listenToStream } from "./eventStream.ts";
import { RefreshQueue } from "./refreshQueue.ts";
import { deleteSavedCopy, loadSavedCopy, writeSavedCopy } from "./savedCopy.ts";
import type { EventSourceFactory, EventSourceLike, SyncOptions, SyncState } from "./types.ts";

const MAX_SSE_ERRORS = 3;
const MAX_BACKOFF_MS = 60_000;

function isNotFound(err: unknown): boolean {
  return err instanceof ApiError && (err.status === 404 || err.kind === "not_found");
}

const EMPTY: SyncState = { ready: false, fromCache: false, inbox: [], threads: {}, unavailable: {}, cursor: 0, connection: "connecting" };

/**
 * Keeps the inbox and open threads up to date: shows the saved copy at once,
 * then follows the numbered change log, live over server-sent events or by
 * polling `events?after=N`. A "reset" (too far behind) reloads everything.
 */
export class SyncEngine {
  private o: Required<Omit<SyncOptions, "eventSource" | "onEvent">> & Pick<SyncOptions, "eventSource" | "onEvent">;
  private state: SyncState = EMPTY;
  /** Cached thread ids, most recently opened first. */
  private order: string[] = [];
  private listeners = new Set<(s: SyncState) => void>();
  private es: EventSourceLike | null = null;
  private sseErrors = 0;
  private queue: RefreshQueue;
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

  constructor(opts: SyncOptions) {
    // An option passed as undefined keeps its default: spreading it would set the
    // poll delay to undefined, and setTimeout(poll, undefined) polls without pause.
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
  }

  getState = (): SyncState => this.state;

  subscribe = (fn: (s: SyncState) => void): (() => void) => {
    this.listeners.add(fn);
    return () => this.listeners.delete(fn);
  };

  /** Loads the saved copy, then connects. Resolves once the saved copy is shown. */
  async start(): Promise<void> {
    if (this.running) return;
    this.running = true;
    this.epoch++;
    this.queue.clear();
    this.threadGeneration.clear();
    this.inboxGeneration = 0;
    const saved = await loadSavedCopy(this.o.storage);
    if (saved) {
      this.order = saved.order ?? [];
      this.checkpoint = saved.cursor;
      this.set({
        ready: true,
        fromCache: true,
        inbox: saved.inbox,
        threads: saved.threads,
        unavailable: {},
        cursor: saved.cursor,
      });
    } else {
      this.checkpoint = 0;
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
    this.running = false;
    this.closeStream();
    this.stopPollTimer();
    this.queue.clear();
    this.epoch++;
    if (this.persistTimer) {
      clearTimeout(this.persistTimer);
      this.persistTimer = null;
    }
    this.order = [];
    this.threadGeneration.clear();
    this.inboxGeneration = 0;
    this.checkpoint = 0;
    this.state = EMPTY;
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

  /** Fetches one thread now. */
  async refreshThread(id: string): Promise<ThreadView> {
    const epoch = this.epoch;
    const generation = ++this.nextRequest;
    this.threadGeneration.set(id, generation);
    try {
      const view = await this.o.client.call("thread-view", { params: { id } });
      if (epoch !== this.epoch || this.threadGeneration.get(id) !== generation) return this.state.threads[id] ?? view;
      this.touch(id);
      const threads = { ...this.state.threads, [id]: view };
      for (const old of this.order.slice(this.o.maxCachedThreads)) delete threads[old];
      this.order = this.order.slice(0, this.o.maxCachedThreads);
      const inbox = this.state.inbox.map((t) => (t.id === id ? { ...t, ...view.thread } : t));
      const unavailable = this.state.unavailable[id] ? this.withoutUnavailable([id]) : this.state.unavailable;
      this.set({ threads, inbox, error: undefined, unavailable });
      this.queue.resolve(`thread:${id}`);
      this.settle();
      this.persist();
      return view;
    } catch (err) {
      const current = epoch === this.epoch && this.threadGeneration.get(id) === generation;
      if (current) {
        if (isNotFound(err)) this.evictThread(id, err instanceof ApiError ? err : new ApiError("not_found", "Not found", 404));
        else this.fail(err);
      }
      throw err;
    }
  }

  /** Drops a thread the server confirmed is gone from the cache, list, saved copy and screen state. */
  private evictThread(id: string, err: ApiError): void {
    this.threadGeneration.set(id, ++this.nextRequest);
    this.queue.resolve(`thread:${id}`);
    const known = !!this.state.threads[id] || this.state.inbox.some((t) => t.id === id) || this.order.includes(id);
    const unavailable = { ...this.state.unavailable, [id]: err };
    if (!known) {
      if (this.state.unavailable[id] !== err) this.set({ unavailable });
      return;
    }
    const threads = { ...this.state.threads };
    delete threads[id];
    this.order = this.order.filter((x) => x !== id);
    const inbox = this.state.inbox.filter((t) => t.id !== id);
    this.set({ threads, inbox, unavailable });
    this.settle();
    this.flushPersist();
  }

  /** Fetches the inbox now; true when it arrived. */
  async refreshInbox(): Promise<boolean> {
    const ok = await this.fetchInbox();
    if (ok) {
      this.queue.resolve("inbox");
      this.settle();
      this.persist();
    }
    return ok;
  }

  private async fetchInbox(): Promise<boolean> {
    const epoch = this.epoch;
    const generation = ++this.nextRequest;
    this.inboxGeneration = generation;
    try {
      const { threads } = await this.o.client.call("threads");
      if (epoch !== this.epoch || this.inboxGeneration !== generation) return false;
      const unavailable = this.withoutUnavailable(threads.map((t) => t.id));
      this.set({ inbox: threads, ready: true, fromCache: false, error: undefined, unavailable });
      this.settle();
      this.persist();
      return true;
    } catch (err) {
      if (epoch === this.epoch && this.inboxGeneration === generation) this.fail(err);
      return false;
    }
  }

  /**
   * Tells the server the owner looked at a thread (thread-read). The thread
   * shows as read at once; the server's answer comes with the next refresh.
   */
  async markRead(id: string): Promise<void> {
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
      this.fail(err);
    }
  }

  private connect(): void {
    if (!this.running) return;
    if (this.o.eventSource) this.openStream(this.o.eventSource);
    else this.startPolling();
  }

  private openStream(factory: EventSourceFactory): void {
    this.set({ connection: this.state.connection === "live" ? "live" : "connecting" });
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
        this.sseErrors = 0;
        if (this.state.connection !== "live") this.set({ connection: "live" });
      },
      opened: () => this.queue.schedule("inbox", () => this.reloadAll()),
      change: (e) => this.apply([e]),
      reset: () => {
        this.closeStream();
        void this.reset().then(() => this.connect());
      },
      error: (closedForGood) => {
        this.sseErrors++;
        // EventSource retries by itself (sending Last-Event-ID). Give up after a few
        // failures in a row, or when it closed for good (e.g. 401), and poll instead.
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
    let ok = true;
    try {
      if (this.state.cursor === 0) {
        const newest = await newestChange(this.o.client);
        // Initialization only counts once the inbox and cached threads loaded;
        // until then the cursor and checkpoint stay where they were.
        ok = await this.reloadAll();
        if (ok) this.set({ cursor: newest });
      } else {
        const outcome = await readChanges(
          this.o.client,
          () => this.state.cursor,
          (events, last) => {
            if (events.length) this.apply(events);
            if (last > this.state.cursor) this.set({ cursor: last });
          },
        );
        if (outcome === "reset") await this.reset();
      }
    } catch (err) {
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
    if (!this.running) return;
    this.pollTimer = setTimeout(() => void this.poll(), this.backoff || this.o.pollMs);
  }

  private apply(events: ChangeEvent[]): void {
    let cursor = this.state.cursor;
    for (const e of events) {
      if (e.seq > cursor) cursor = e.seq;
      this.o.onEvent?.(e);
      if (e.thread && this.state.threads[e.thread]) {
        const id = e.thread;
        // Invalidate any refresh that started before this change arrived.
        this.threadGeneration.set(id, ++this.nextRequest);
        this.queue.schedule(`thread:${id}`, () =>
          this.refreshThread(id).then(
            () => true,
            () => false,
          ),
        );
      }
    }
    if (cursor !== this.state.cursor) this.set({ cursor });
    this.inboxGeneration = ++this.nextRequest;
    this.queue.schedule("inbox", () => this.refreshInbox());
    this.persist();
  }

  /** Advances the saved cursor only after initialization and once no refresh is owed. */
  private settle(): void {
    if (this.state.ready && this.queue.isEmpty && this.reloading === 0) this.checkpoint = this.state.cursor;
  }

  /** Too far behind: forget the cursor and reload everything. */
  private async reset(): Promise<void> {
    this.epoch++;
    this.queue.clear();
    this.threadGeneration.clear();
    this.inboxGeneration = 0;
    this.set({ cursor: 0 });
    if (!this.o.eventSource) return; // polling finds the newest number itself
    await this.reloadAll();
  }

  private async reloadAll(): Promise<boolean> {
    this.reloading++;
    let ok = false;
    try {
      ok = await this.fetchInbox();
      const results = await Promise.all(
        this.order.map((id) =>
          this.refreshThread(id).then(
            () => true,
            () => false,
          ),
        ),
      );
      ok = ok && results.every(Boolean);
      return ok;
    } finally {
      this.reloading--;
      if (ok) this.settle();
    }
  }

  private touch(id: string): void {
    this.order = [id, ...this.order.filter((x) => x !== id)];
  }

  private withoutUnavailable(ids: readonly string[]): Record<string, ApiError> {
    const u = this.state.unavailable;
    if (!ids.some((id) => u[id])) return u;
    const next = { ...u };
    for (const id of ids) delete next[id];
    return next;
  }

  private fail(err: unknown): void {
    if (err instanceof ApiError) {
      this.set({ error: err, connection: err.offline ? "offline" : this.state.connection });
    }
  }

  private writeCopy(): void {
    const s = this.state;
    writeSavedCopy(this.o.storage, { v: 1, inbox: s.inbox, threads: s.threads, order: this.order, cursor: this.checkpoint });
  }

  private persist(): void {
    if (this.persistTimer) return;
    this.persistTimer = setTimeout(() => {
      this.persistTimer = null;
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
