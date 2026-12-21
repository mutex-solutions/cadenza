/** Thread refreshes: applies fresh views under generations and evicts confirmed deletions. */
import type { ThreadView } from "../api.gen.ts";
import { ApiError, type Client } from "../client.ts";
import type { RefreshQueue, RefreshResult } from "./refreshQueue.ts";
import type { SyncState } from "./types.ts";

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

interface ThreadRefreshHost {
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
  touch(id: string): void;
  set(patch: Partial<SyncState>): void;
  fail(err: unknown): void;
  settle(): void;
  persist(): void;
  flushPersist(): void;
}

function isNotFound(err: unknown): boolean {
  return err instanceof ApiError && (err.status === 404 || err.kind === "not_found");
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
  constructor(private readonly h: ThreadRefreshHost) {}

  async fetch(id: string): Promise<ThreadLoad> {
    const request = this.h.beginRequest(id);
    try {
      const view = await this.h.client.call("thread-view", { params: { id } });
      if (!this.h.isCurrent(id, request)) {
        const state = this.h.getState();
        // A restart (the app coming back to the front) made this answer stale, but nothing shows the thread yet:
        // keep it, or a screen opening it waits forever. A thread found gone since stays gone.
        if (!state.threads[id] && !state.unavailable[id] && this.h.isSameSession(request)) {
          this.apply(id, view);
          return { result: "ok", view };
        }
        return { result: "stale", view: state.threads[id] ?? view };
      }
      this.apply(id, view);
      return { result: "ok", view };
    } catch (err) {
      if (!this.h.isCurrent(id, request)) return { result: "stale", error: err };
      if (isNotFound(err)) {
        this.evict(id, err instanceof ApiError ? err : new ApiError("not_found", "Not found", 404));
        return { result: "ok", error: err };
      }
      this.h.fail(err);
      return { result: isStopError(err) ? "stop" : "retry", error: err };
    }
  }

  private apply(id: string, view: ThreadView): void {
    this.h.touch(id);
    const state = this.h.getState();
    const order = this.h.getOrder();
    const threads = { ...state.threads, [id]: view };
    for (const old of order.slice(this.h.maxCachedThreads)) delete threads[old];
    this.h.setOrder(order.slice(0, this.h.maxCachedThreads));
    const inbox = state.inbox.map((t) => (t.id === id ? { ...t, ...view.thread } : t));
    const unavailable = state.unavailable[id] ? withoutUnavailable(state.unavailable, [id]) : state.unavailable;
    this.h.set({ threads, inbox, error: undefined, unavailable });
    this.h.queue.resolve(`thread:${id}`);
    this.h.settle();
    this.h.persist();
  }

  /** Drops a thread the server confirmed is gone from the cache, list, saved copy and screen state. */
  private evict(id: string, err: ApiError): void {
    this.h.invalidateThread(id);
    this.h.queue.resolve(`thread:${id}`);
    const state = this.h.getState();
    const order = this.h.getOrder();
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
