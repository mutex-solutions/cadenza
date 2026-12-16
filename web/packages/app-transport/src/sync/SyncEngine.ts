/** The sync engine: keeps the inbox and recently opened threads current and saved for offline use. */
import type { Event as ChangeEvent, ThreadView } from "../api.gen.ts";
import { ApiError } from "../client.ts";
import { Debouncer } from "./debouncer.ts";
import { newestChange, readChanges } from "./eventLog.ts";
import { listenToStream } from "./eventStream.ts";
import { deleteSavedCopy, loadSavedCopy, writeSavedCopy } from "./savedCopy.ts";
import type { EventSourceFactory, EventSourceLike, SyncOptions, SyncState } from "./types.ts";

const MAX_SSE_ERRORS = 3;
const MAX_BACKOFF_MS = 60_000;

function isNotFound(err: unknown): boolean {
  return err instanceof ApiError && (err.status === 404 || err.kind === "not_found");
}

const EMPTY: SyncState = { ready: false, fromCache: false, inbox: [], threads: {}, cursor: 0, connection: "connecting" };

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
  private debouncer: Debouncer;
  private pollTimer: ReturnType<typeof setTimeout> | null = null;
  private backoff = 0;
  private running = false;
  private persistTimer: ReturnType<typeof setTimeout> | null = null;
  /** The last change number whose refreshes all succeeded; this is what the saved copy keeps. */
  private checkpoint = 0;
  /** Refreshes owed for applied changes, by debouncer key, with the newest version asked for. */
  private pending = new Map<string, number>();
  private refreshVersion = 0;
  private reloading = 0;

  constructor(opts: SyncOptions) {
    // An option passed as undefined keeps its default: spreading it would set the
    // poll delay to undefined, and setTimeout(poll, undefined) polls without pause.
    this.o = {
      ...opts,
      pollMs: opts.pollMs ?? 5000,
      debounceMs: opts.debounceMs ?? 150,
      maxCachedThreads: opts.maxCachedThreads ?? 30,
    };
    this.debouncer = new Debouncer(this.o.debounceMs, () => this.running);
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
    const saved = await loadSavedCopy(this.o.storage);
    this.pending.clear();
    if (saved) {
      this.order = saved.order ?? [];
      this.checkpoint = saved.cursor;
      this.set({ ready: true, fromCache: true, inbox: saved.inbox, threads: saved.threads, cursor: saved.cursor });
    } else {
      this.checkpoint = 0;
    }
    this.connect();
  }

  /** Stops following changes. The saved copy stays. */
  stop(): void {
    this.running = false;
    this.closeStream();
    this.stopPollTimer();
    this.debouncer.cancelAll();
    if (this.persistTimer) {
      clearTimeout(this.persistTimer);
      this.persistTimer = null;
    }
  }

  /** Drops the saved copy, e.g. on logout. */
  async clear(): Promise<void> {
    this.stop();
    this.order = [];
    this.pending.clear();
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
    try {
      const view = await this.o.client.call("thread-view", { params: { id } });
      this.touch(id);
      const threads = { ...this.state.threads, [id]: view };
      for (const old of this.order.slice(this.o.maxCachedThreads)) delete threads[old];
      this.order = this.order.slice(0, this.o.maxCachedThreads);
      const inbox = this.state.inbox.map((t) => (t.id === id ? { ...t, ...view.thread } : t));
      this.set({ threads, inbox, error: undefined });
      this.settle();
      this.persist();
      return view;
    } catch (err) {
      if (isNotFound(err)) this.evictThread(id);
      else this.fail(err);
      throw err;
    }
  }

  /** Drops a thread the server confirmed is gone from the cache, list and saved copy. */
  private evictThread(id: string): void {
    const known = !!this.state.threads[id] || this.state.inbox.some((t) => t.id === id) || this.order.includes(id);
    this.pending.delete(`thread:${id}`);
    if (!known) return;
    const threads = { ...this.state.threads };
    delete threads[id];
    this.order = this.order.filter((x) => x !== id);
    const inbox = this.state.inbox.filter((t) => t.id !== id);
    this.set({ threads, inbox });
    this.settle();
    this.persist();
  }

  /** Fetches the inbox now; true when it arrived. */
  async refreshInbox(): Promise<boolean> {
    try {
      const { threads } = await this.o.client.call("threads");
      this.set({ inbox: threads, ready: true, fromCache: false, error: undefined });
      this.settle();
      this.persist();
      return true;
    } catch (err) {
      this.fail(err);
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
      opened: () => this.scheduleRefresh("inbox", () => this.reloadAll()),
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
    try {
      if (this.state.cursor === 0) {
        this.set({ cursor: await newestChange(this.o.client) });
        await this.reloadAll();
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
      this.backoff = 0;
      this.set({ connection: "polling", error: undefined });
      this.settle();
      this.persist();
    } catch (err) {
      this.fail(err);
      if (err instanceof ApiError && err.unauthorized) return; // the app shows the login screen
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
        this.scheduleRefresh(`thread:${id}`, () =>
          this.refreshThread(id).then(
            () => true,
            () => false,
          ),
        );
      }
    }
    if (cursor !== this.state.cursor) this.set({ cursor });
    this.scheduleRefresh("inbox", () => this.refreshInbox());
    this.persist();
  }

  /** Queues a refresh under key; the checkpoint waits until every queued refresh succeeds. */
  private scheduleRefresh(key: string, work: () => Promise<boolean>): void {
    const version = ++this.refreshVersion;
    this.pending.set(key, version);
    this.debouncer.run(key, () => {
      void work().then(
        (ok) => {
          if (!ok || this.pending.get(key) !== version) return;
          this.pending.delete(key);
          this.settle();
          this.persist();
        },
        () => undefined,
      );
    });
  }

  /** Advances the saved cursor only when no refresh is owed. */
  private settle(): void {
    if (this.pending.size === 0 && this.reloading === 0) this.checkpoint = this.state.cursor;
  }

  /** Too far behind: forget the cursor and reload everything. */
  private async reset(): Promise<void> {
    this.pending.clear();
    this.debouncer.cancelAll();
    this.set({ cursor: 0 });
    if (!this.o.eventSource) return; // polling finds the newest number itself
    await this.reloadAll();
  }

  private async reloadAll(): Promise<boolean> {
    this.reloading++;
    let ok = false;
    try {
      ok = await this.refreshInbox();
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

  private fail(err: unknown): void {
    if (err instanceof ApiError) {
      this.set({ error: err, connection: err.offline ? "offline" : this.state.connection });
    }
  }

  private persist(): void {
    if (this.persistTimer) return;
    this.persistTimer = setTimeout(() => {
      this.persistTimer = null;
      const s = this.state;
      writeSavedCopy(this.o.storage, { v: 1, inbox: s.inbox, threads: s.threads, order: this.order, cursor: this.checkpoint });
    }, 0);
  }

  private set(patch: Partial<SyncState>): void {
    this.state = { ...this.state, ...patch };
    this.emit();
  }

  private emit(): void {
    for (const fn of this.listeners) fn(this.state);
  }
}
