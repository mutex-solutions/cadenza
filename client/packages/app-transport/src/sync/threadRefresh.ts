/** Thread refreshes: applies fresh views under generations and evicts confirmed deletions. */
import type { ThreadView } from "../api.gen.ts";
import { ApiError, type Client } from "../client.ts";
import { isNotFound } from "../gone.ts";
import { readMark } from "./readMark.ts";
import type { RefreshQueue, RefreshResult } from "./refreshQueue.ts";
import type { SyncOptions, SyncState } from "./types.ts";

interface ThreadLoad {
  result: RefreshResult;
  view?: ThreadView;
  error?: unknown;
}

interface ThreadRequest {
  epoch: number;
  generation: number;
  /** The engine's session: it changes when the saved copy is dropped (sign out). */
  session: number;
}

interface ThreadRefreshHost extends Pick<SyncOptions, "onGone"> {
  readonly client: Client;
  readonly queue: RefreshQueue;
  readonly maxCachedThreads: number;
  getState(): SyncState;
  getOrder(): readonly string[];
  setOrder(order: string[]): void;
  beginRequest(id: string): ThreadRequest;
  isCurrent(id: string, req: ThreadRequest): boolean;
  isSameSession(req: ThreadRequest): boolean;
  invalidateThread(id: string): void;
  set(patch: Partial<SyncState>): void;
  fail(err: unknown): void;
  settle(): void;
  persist(): void;
  flushPersist(): void;
}

/** Whether a failed refresh should stop retrying rather than keep trying. */
export function isStopError(err: unknown): boolean {
  return err instanceof ApiError && (err.unauthorized || err.status === 403 || err.kind === "forbidden");
}

/** Clears unavailable entries for threads the server just listed. */
export function withoutUnavailable(unavailable: Record<string, ApiError>, ids: readonly string[]): Record<string, ApiError> {
  if (!ids.some((id) => unavailable[id])) return unavailable;
  const next = { ...unavailable };
  for (const id of ids) delete next[id];
  return next;
}

/** Fetches one thread into the cache, ignoring older answers and dropping confirmed 404s. */
export class ThreadRefresh {
  /** How many reads of each thread have not answered yet. */
  private running = new Map<string, number>();
  /** When each thread was last opened, as a rising number: background answers must not change which ones are kept. */
  private openedAt = new Map<string, number>();
  private opens = 0;
  private retries = new Map<string, { missed?: () => void }>();

  constructor(private readonly h: ThreadRefreshHost) {}

  /** Whether a read of this thread has not answered yet. */
  reading(id: string): boolean {
    return this.running.has(id);
  }

  readingNow(): string[] {
    return [...this.running.keys()];
  }

  /** You read it on another device: what is kept here loses the mark too, unless it changed since. */
  readElsewhere(id: string, at: number): void {
    const state = this.h.getState();
    const thread = state.threads[id]?.thread;
    if (!thread?.unread || thread.updated_at > at) return;
    this.h.set(readMark(state, id).patch);
    this.h.persist();
  }

  /** Someone opened this thread: returns the cached ids with it first, if it is one of them. */
  opened(id: string, order: string[]): string[] {
    this.openedAt.set(id, ++this.opens);
    return order.includes(id) ? [id, ...order.filter((x) => x !== id)] : order;
  }

  /** Forgets the reads still running and what was opened, on sign-out: they are not the next account's. */
  forget(): void {
    this.retries.clear();
    this.running = new Map();
    this.openedAt = new Map();
  }

  /** A reconnect can owe a newer copy than the page's retry. Wait for it rather than racing it. If it
   * fails, the page still owns the backoff; a later read will already include the missed changes. */
  afterRetry(id: string, missed: () => void): boolean {
    const retry = this.retries.get(id);
    if (!retry) return false;
    retry.missed = missed;
    return true;
  }

  async fetch(id: string, retry?: AbortSignal): Promise<ThreadLoad> {
    const opening = retry ? {} : undefined;
    if (opening) this.retries.set(id, opening);
    const running = this.running;
    running.set(id, (running.get(id) ?? 0) + 1);
    try {
      return await this.read(id, retry);
    } finally {
      const pending = this.retries.get(id);
      if (pending && pending === opening) {
        this.retries.delete(id);
        if (this.h.getState().threads[id]) pending.missed?.();
      }
      const left = (running.get(id) ?? 1) - 1;
      if (left) running.set(id, left);
      else if (running === this.running) {
        running.delete(id);
        this.h.invalidateThread(id);
        // A queued retry still needs the opening's place, even if the first read failed.
        if (!this.h.getState().threads[id] && !this.h.queue.has(`thread:${id}`)) this.openedAt.delete(id);
      }
    }
  }

  private async read(id: string, signal?: AbortSignal): Promise<ThreadLoad> {
    const request = this.h.beginRequest(id);
    try {
      const view = await this.h.client.call("thread-view", { params: { id }, signal });
      if (!this.h.isCurrent(id, request)) {
        const state = this.h.getState();
        // A restart (the app coming back to the front) or a change made this answer stale, but nothing shows the
        // thread yet: keep it, or a screen opening it waits forever. The newer read stays owed. A thread found gone
        // since stays gone.
        if (!state.threads[id] && !state.unavailable[id] && this.h.isSameSession(request)) {
          this.apply(id, view);
        }
        return { result: "stale", view: state.threads[id] ?? view };
      }
      this.h.queue.resolve(`thread:${id}`);
      this.apply(id, view);
      return { result: "ok", view };
    } catch (err) {
      if (!this.h.isCurrent(id, request)) return { result: "stale", error: err };
      // Any other 404 says nothing of this thread: a saved copy stays, and without one the screen says what is wrong.
      if (err instanceof ApiError && (isNotFound(err) || (err.status === 404 && !this.h.getState().threads[id]))) {
        this.evict(id, err);
        return { result: "ok", error: err };
      }
      if (err instanceof ApiError && err.reason === "needs_update") {
        this.refuse(id, err);
        return { result: "ok", error: err };
      }
      this.h.fail(err);
      return { result: isStopError(err) ? "stop" : "retry", error: err };
    }
  }

  private apply(id: string, view: ThreadView): void {
    const state = this.h.getState();
    const order = this.placed(id);
    const threads = { ...state.threads, [id]: view };
    for (const old of order.slice(this.h.maxCachedThreads)) {
      delete threads[old];
      if (!this.reading(old)) this.openedAt.delete(old);
    }
    this.h.setOrder(order.slice(0, this.h.maxCachedThreads));
    const inbox = state.inbox.map((t) => (t.id === id ? { ...t, ...view.thread } : t));
    const unavailable = state.unavailable[id] ? withoutUnavailable(state.unavailable, [id]) : state.unavailable;
    this.h.set({ threads, inbox, error: undefined, unavailable });
    this.h.settle();
    this.h.persist();
  }

  /** The cached ids with this one among them, newest opened first. */
  private placed(id: string): string[] {
    const order = [...this.h.getOrder()];
    if (order.includes(id)) return order;
    const at = this.openedAt.get(id) ?? 0;
    const older = order.findIndex((x) => (this.openedAt.get(x) ?? 0) < at);
    order.splice(older < 0 ? order.length : older, 0, id);
    return order;
  }

  /**
   * The server has the thread but gives it only to a newer app: the copy from before would show others' words as the
   * owner's, so it goes and the screen says why. Its row in the lists stays.
   */
  private refuse(id: string, err: ApiError): void {
    this.h.queue.resolve(`thread:${id}`);
    const { [id]: _, ...threads } = this.h.getState().threads;
    this.h.setOrder(this.h.getOrder().filter((x) => x !== id));
    this.h.set({ threads, unavailable: { ...this.h.getState().unavailable, [id]: err } });
    this.h.settle();
    this.h.flushPersist();
  }

  /** Drops a thread the server confirmed is gone from the cache, list, saved copy and screen state. */
  private evict(id: string, err: ApiError): void {
    this.h.invalidateThread(id);
    this.h.queue.resolve(`thread:${id}`);
    const state = this.h.getState();
    const order = this.h.getOrder();
    this.h.onGone?.(id, state.threads[id]);
    const known = !!state.threads[id] || state.inbox.some((t) => t.id === id) || order.includes(id);
    const unavailable = { ...state.unavailable, [id]: err };
    if (!known) {
      if (state.unavailable[id] !== err) this.h.set({ unavailable });
      return;
    }
    const threads = { ...state.threads };
    delete threads[id];
    this.h.setOrder(order.filter((x) => x !== id));
    const inbox = state.inbox.filter((t) => t.id !== id);
    this.h.set({ threads, inbox, unavailable });
    this.h.settle();
    this.h.flushPersist();
  }
}
