import type { Event as ChangeEvent, ThreadView } from "../api.gen.ts";
import { steadyNow } from "../serverClock.ts";
import { ApiError } from "../client.ts";
import { ChangeFeed, changedThread, deviceChange } from "./changeFeed.ts";
import { EMPTY, MAX_BACKOFF_MS, MAX_SSE_ERRORS, REST_POLL_MS, syncOptions, waitAfter } from "./defaults.ts";
import { newestChange, readChanges } from "./eventLog.ts";
import { listenToStream } from "./eventStream.ts";
import { FirstReads } from "./firstReads.ts";
import { readMark } from "./readMark.ts";
import { RefreshQueue, type RefreshResult } from "./refreshQueue.ts";
import { CopyKeeper, savedCopy, underWhatShows } from "./savedCopy.ts";
import { ThreadRefresh, isStopError, withoutUnavailable } from "./threadRefresh.ts";
import type { EventSourceFactory, EventSourceLike, SyncOptions, SyncState } from "./types.ts";
import { UnansweredReads } from "./unansweredReads.ts";

/** Keeps the inbox and open threads current: the saved copy at once, then the change log, live or by polling. */
export class SyncEngine {
  private o: ReturnType<typeof syncOptions>;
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
  private retryAt = 0;
  private running = false;
  readonly firstReads = new FirstReads(() => this.running);
  private starting = false;
  private copy: CopyKeeper;
  /** The last change number whose refreshes all succeeded; this is what the saved copy keeps. */
  private checkpoint = 0;
  /** Bumped by start/stop/reset so responses from a previous run are ignored. */
  private epoch = 0;
  /** Latest request number per inbox/thread, so an older answer can't overwrite a newer one. */
  private nextRequest = 0;
  private inboxGeneration = 0;
  private threadGeneration = new Map<string, number>();
  /** Bumped by clear(), so responses from the previous session are ignored. */
  private gen = 0;
  /** True once this run has followed the server from a known point. */
  private loaded = false;
  /** Missed events or a failed request: the screens still need to hear about it. */
  private untold = false;
  private unanswered: UnansweredReads;
  private resting = false;
  /** Bumped when polling stops, so a poll still on its way neither reports nor asks again beside what replaced it. */
  private polls = 0;
  /** A zero cursor can mean either cold start or a successfully read, still empty log. */
  private emptyPoll = -1;

  constructor(opts: SyncOptions) {
    this.changes = new ChangeFeed(opts, (id, at) => this.threads.readElsewhere(id, at));
    this.o = syncOptions(opts);
    this.unanswered = new UnansweredReads(opts.reads, () => this.tellSoon(true));
    this.copy = new CopyKeeper(this.o.storage, () => savedCopy(this.state, this.order, this.checkpoint));
    this.queue = new RefreshQueue(
      this.o.debounceMs,
      () => this.running,
      () => this.settle(),
    );
    this.threads = new ThreadRefresh({
      client: this.o.client,
      onGone: opts.onGone,
      queue: this.queue,
      maxCachedThreads: this.o.maxCachedThreads,
      getState: () => this.state,
      getOrder: () => this.order,
      setOrder: (order) => void (this.order = order),
      beginRequest: (id) => {
        const epoch = this.epoch;
        const generation = ++this.nextRequest;
        this.threadGeneration.set(id, generation);
        return { epoch, generation, session: this.gen };
      },
      isCurrent: (id, req) => req.epoch === this.epoch && this.threadGeneration.get(id) === req.generation,
      isSameSession: (req) => req.session === this.gen,
      invalidateThread: (id) => void this.threadGeneration.delete(id),
      set: (patch) => this.set(patch),
      fail: (err) => this.fail(err),
      settle: () => this.settle(),
      persist: () => this.copy.saveSoon(),
      flushPersist: () => this.copy.saveNow(),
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
    const after = this.firstReads.take();
    const epoch = ++this.epoch;
    this.starting = true;
    this.loaded = false;
    this.untold = false;
    this.queue.clear();
    this.threadGeneration.clear();
    this.inboxGeneration = 0;
    const saved = await this.copy.load();
    if (epoch !== this.epoch) return;
    if (saved) {
      const { order, threads } = underWhatShows(saved, this.order, this.state);
      this.order = order;
      this.checkpoint = saved.cursor;
      this.set({ ready: true, fromCache: true, inbox: saved.inbox, threads, cursor: saved.cursor || after });
    } else {
      this.checkpoint = 0;
      this.set({ cursor: after });
    }
    if (epoch !== this.epoch) return;
    this.starting = false;
    if (this.state.cursor || this.retryAt > steadyNow()) this.firstReads.release();
    this.connect();
  }

  /** Stops following changes, flushing any pending save. The saved copy stays. */
  stop(): void {
    this.running = false;
    this.firstReads.stop();
    this.closeStream();
    this.stopPolling();
    this.queue.cancel();
    this.epoch++;
    this.copy.finish();
  }

  /** Drops the saved copy, e.g. on logout. */
  async clear(): Promise<void> {
    this.stop();
    this.gen++;
    this.unanswered.told();
    this.queue.clear();
    this.threads.forget();
    this.order = [];
    this.threadGeneration.clear();
    this.inboxGeneration = 0;
    this.checkpoint = 0;
    this.retryAt = 0;
    this.state = EMPTY;
    await Promise.all([this.copy.drop(), this.o.onClear?.()]);
    this.emit();
  }

  /** Reconnects now, e.g. when the device comes back online. */
  reconnect(): void {
    if (!this.running) return;
    this.closeStream();
    this.stopPolling();
    this.backoff = 0;
    this.connect();
  }

  /** The server answered another call: it is not out of reach any more, and the changes are asked for now. */
  answered(): void {
    if (!this.running || this.state.connection !== "offline") return;
    this.set({ connection: "connecting", error: undefined });
    this.reconnect();
  }

  /**
   * While nobody looks: lets go of the live stream, which holds one of the few connections a browser opens to a server
   * over HTTP/1.1, and asks for changes now and then.
   */
  rest(): void {
    this.resting = true;
    if (!this.running || this.starting || !this.o.eventSource) return;
    this.closeStream();
    this.startPolling();
  }

  /** Follows changes live again after a rest. */
  wake(): void {
    if (!this.resting) return;
    this.resting = false;
    this.reconnect();
  }

  /** A saved copy, if any, and a fresh one. A page retrying its first read can cancel it when it closes. */
  async openThread(id: string, retry?: AbortSignal): Promise<ThreadView> {
    const cached = this.state.threads[id];
    if (cached) {
      void this.refreshThread(id).catch(() => undefined);
      return cached;
    }
    return this.refreshThread(id, retry);
  }

  async refreshThread(id: string, retry?: AbortSignal): Promise<ThreadView> {
    this.order = this.threads.opened(id, this.order);
    const { view, error } = await this.threads.fetch(id, retry);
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
    }
    return result;
  }

  private async fetchInbox(): Promise<RefreshResult> {
    const epoch = this.epoch;
    const generation = ++this.nextRequest;
    this.inboxGeneration = generation;
    try {
      // Only ownership and restored access need the inbox. Older servers return complete summaries.
      const skip = this.o.libraryOnly && !Object.keys(this.state.unavailable).length;
      const page = skip ? undefined : await this.o.client.call("threads", { query: { ids: true } });
      const threads = page?.ids?.map((id) => ({ id })) ?? page?.threads ?? [];
      const newest = this.inboxGeneration === generation;
      // Nothing shows yet: an answer older than a change is better than none, but the newer read stays owed.
      if (epoch !== this.epoch || (!newest && this.state.ready)) return "stale";
      const back = threads.map((t) => t.id).filter((id) => this.state.unavailable[id]);
      const unavailable = withoutUnavailable(this.state.unavailable, back);
      // A screen may still show one of these as gone: it needs the thread, not only its place in the list.
      for (const id of back) this.scheduleThread(id);
      this.set({ inbox: threads, ready: true, fromCache: false, error: undefined, unavailable });
      this.settle();
      this.copy.saveSoon();
      return newest ? "ok" : "stale";
    } catch (err) {
      if (epoch !== this.epoch || this.inboxGeneration !== generation) return "stale";
      this.fail(err);
      return isStopError(err) ? "stop" : "retry";
    }
  }

  /** Shows a thread as read at once and tells the server; its answer comes with the next refresh. */
  async markRead(id: string): Promise<void> {
    const gen = this.gen;
    const mark = readMark(this.state, id);
    this.set(mark.patch);
    this.copy.saveSoon();
    try {
      await this.o.client.call("thread-read", { params: { id } });
    } catch (err) {
      if (gen !== this.gen) return;
      this.set(mark.undo(this.state));
      this.copy.saveSoon();
      this.fail(err);
      this.changes.resync();
    }
  }

  private connect(): void {
    if (!this.running || this.starting) return;
    if (this.o.eventSource && !this.resting) this.openStream(this.o.eventSource);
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
      return this.startPolling();
    }
    this.es = es;
    listenToStream(es, () => gen === this.gen && this.running, {
      alive: () => {
        this.sseErrors = 0;
        if (this.state.connection !== "live") this.set({ connection: "live" });
      },
      opened: () => {
        this.unanswered.heard();
        // A stream with a starting number gets missed changes one by one.
        this.catchUp(c > 0 && !this.loaded);
      },
      change: (e) => this.apply([e]),
      reset: () => {
        this.closeStream();
        this.reset();
        this.connect();
      },
      error: (closedForGood) => {
        this.sseErrors++;
        // Before the first load, what the screens asked for may have failed as well.
        this.untold ||= !this.loaded;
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

  private stopPolling(): void {
    this.polls++;
    if (this.pollTimer) clearTimeout(this.pollTimer);
    this.pollTimer = null;
  }

  private startPolling(): void {
    if (!this.running) return;
    this.stopPolling();
    void this.poll();
  }

  private async poll(): Promise<void> {
    if (!this.running) return;
    const remaining = this.retryAt - steadyNow();
    if (remaining > 0) return this.pollIn(remaining);
    const polls = this.polls;
    const active = () => polls === this.polls;
    let ok = true;
    try {
      if (this.state.cursor === 0) {
        const newest = await newestChange(this.o.client);
        if (!active()) return;
        const screensWaiting = this.firstReads.release();
        // Until the inbox has loaded, the cursor stays where it was; the checkpoint waits for the open threads too.
        const unchanged =
          !newest &&
          this.emptyPoll === polls &&
          !this.untold &&
          !this.order.length &&
          !this.threads.readingNow().length &&
          !Object.keys(this.state.unavailable).length;
        const inbox = unchanged ? "ok" : await this.fetchInbox();
        if (!active()) return;
        if (inbox === "stop") return;
        ok = inbox === "ok";
        if (ok && !unchanged) {
          this.emptyPoll = !newest && !this.state.inbox.length ? polls : -1;
          this.readThreadsAgain();
          this.set({ cursor: newest });
          // An empty change log has nothing to miss: stay quiet until its first change.
          if (newest > 0 && !screensWaiting) this.tellScreens();
        }
      } else {
        const outcome = await readChanges(
          this.o.client,
          () => this.state.cursor,
          (events, last) => {
            if (!active()) return false;
            if (events.length) this.apply(events);
            if (last > this.state.cursor) this.set({ cursor: last });
            return true;
          },
        );
        if (!active()) return;
        if (outcome === "reset") this.reset();
      }
    } catch (err) {
      if (!active()) return;
      this.firstReads.release();
      this.fail(err);
      if (err instanceof ApiError && err.unauthorized) return; // the app shows the login screen
      ok = false;
    }
    if (ok) {
      this.unanswered.heard();
      if (this.untold) this.tellScreens();
      this.backoff = 0;
      this.set({ connection: "polling", error: undefined });
      this.settle();
    } else {
      this.backoff = Math.min(this.backoff ? this.backoff * 2 : this.o.pollMs * 2, MAX_BACKOFF_MS);
      const floor = (this.state.error?.retryAfter ?? 0) * 1000;
      const delay = waitAfter(this.backoff, floor);
      if (floor > 0) this.retryAt = steadyNow() + delay;
      return this.pollIn(delay);
    }
    this.pollIn(this.resting ? REST_POLL_MS : this.o.pollMs);
  }

  private pollIn(delay: number): void {
    this.pollTimer = setTimeout(() => void this.poll(), Math.min(delay, 2_147_483_647));
  }

  private apply(events: ChangeEvent[]): void {
    let cursor = this.state.cursor;
    for (const e of events) {
      if (e.seq > cursor) cursor = e.seq;
      this.changes.change(e);
      // One found gone may be back (its delete was undone), with a screen still open on it.
      // One whose first read has not answered yet may get an answer older than this change.
      const id = changedThread(e);
      if (id && (this.state.threads[id] || this.state.unavailable[id] || this.threads.reading(id))) this.scheduleThread(id);
    }
    if (cursor !== this.state.cursor) this.set({ cursor });
    if (events.some((e) => !deviceChange(e.kind))) this.readInboxAgain();
    else this.settle();
  }

  /** Something changed since any inbox read now running was asked for, so its answer no longer counts as the newest. */
  private readInboxAgain(): void {
    this.inboxGeneration = ++this.nextRequest;
    this.queue.schedule("inbox", () => this.refreshInboxQueued());
  }

  /** The cached threads, and those whose first read has not answered: that answer may be older than what was missed. */
  private readThreadsAgain(): void {
    for (const id of new Set([...this.order, ...this.threads.readingNow()])) this.scheduleThread(id);
  }

  /** Reads a thread again soon, and after a failure until it arrives; several asks at once make one read. */
  scheduleThread(id: string): void {
    if (this.threads.afterRetry(id, () => this.scheduleThread(id))) return;
    // Only a read started after this change may satisfy it, including changes without a thread id.
    this.threadGeneration.delete(id);
    this.queue.schedule(`thread:${id}`, () => this.threads.fetch(id).then((out) => out.result));
  }

  /** Advances the saved cursor only after initialization and once no refresh is owed. */
  private settle(): void {
    if (this.state.ready && this.queue.isEmpty && this.checkpoint !== this.state.cursor) {
      this.checkpoint = this.state.cursor;
      this.copy.saveSoon();
    }
  }

  /** Too far behind: forget the cursor and reload everything. */
  private reset(): void {
    this.loaded = true;
    this.epoch++;
    this.queue.clear();
    this.threadGeneration.clear();
    this.inboxGeneration = 0;
    this.set({ cursor: 0 });
    if (this.o.eventSource) this.catchUp(false); // polling finds the newest number itself
  }

  /** Without replay, a screen that read before the stream opened can have missed a change. */
  private catchUp(replays: boolean): void {
    this.readInboxAgain();
    this.readThreadsAgain();
    this.tellSoon(!replays);
  }

  /** Several reasons to tell the screens at once make one. */
  private tellSoon(untold: boolean): void {
    this.untold ||= untold;
    this.queue.schedule("screens", async () => {
      if (this.untold) this.tellScreens();
      this.loaded = true;
      return "ok";
    });
  }

  /** Changes were missed without an onEvent for them: whoever follows changes must read again. */
  private tellScreens(): void {
    this.untold = false;
    this.loaded = true;
    this.unanswered.told();
    this.changes.resync();
  }

  private fail(err: unknown): void {
    if (err instanceof ApiError) {
      this.untold ||= err.offline;
      this.set({ error: err, connection: err.offline ? "offline" : this.state.connection });
    }
  }

  private set(patch: Partial<SyncState>): void {
    this.state = { ...this.state, ...patch };
    this.emit();
  }

  private emit(): void {
    for (const fn of this.listeners) fn(this.state);
  }
}
