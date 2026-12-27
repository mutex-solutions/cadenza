/** Debounced, retried refreshes keyed by what they refresh. */
import { Debouncer } from "./debouncer.ts";

const MAX_RETRY_MS = 60_000;

/** What a refresh attempt told the queue to do next. */
export type RefreshResult = "ok" | "retry" | "stop" | "stale";

export class RefreshQueue {
  private pending = new Map<string, number>();
  private timers = new Map<string, ReturnType<typeof setTimeout>>();
  private attempts = new Map<string, number>();
  private version = 0;
  private debouncer: Debouncer;

  constructor(
    private readonly debounceMs: number,
    private readonly isRunning: () => boolean,
    private readonly onDone: () => void,
  ) {
    this.debouncer = new Debouncer(debounceMs, isRunning);
  }

  /** True when every queued refresh has succeeded. */
  get isEmpty(): boolean {
    return this.pending.size === 0;
  }

  has(key: string): boolean {
    return this.pending.has(key);
  }

  /** Queues work under key after the debounce delay; a newer schedule replaces the old one and its backoff. */
  schedule(key: string, work: () => Promise<RefreshResult>): void {
    const token = ++this.version;
    this.pending.set(key, token);
    this.clearRetry(key);
    this.debouncer.run(key, () => void this.run(key, token, work));
  }

  /** Marks a key done without running it, e.g. after a manual refresh made it unnecessary. */
  resolve(key: string): void {
    this.pending.delete(key);
    this.clearRetry(key);
  }

  /** Cancels queued refreshes and retries; pending keys stay until clear or start. */
  cancel(): void {
    this.debouncer.cancelAll();
    this.clearRetries();
  }

  /** Cancels everything and forgets pending keys. */
  clear(): void {
    this.pending.clear();
    this.cancel();
  }

  private async run(key: string, token: number, work: () => Promise<RefreshResult>): Promise<void> {
    // A manual read may have satisfied this change during the debounce delay.
    if (this.pending.get(key) !== token) return;
    let result: RefreshResult;
    try {
      result = await work();
    } catch {
      result = "retry";
    }
    const current = this.pending.get(key) === token;
    if (result === "ok") {
      if (current) {
        this.pending.delete(key);
        this.clearRetry(key);
        this.onDone();
      } else if (!this.pending.has(key)) {
        this.clearRetry(key);
        this.onDone();
      }
      return;
    }
    if (!this.isRunning() || !current) return;
    if (result === "retry" || result === "stale") this.scheduleRetry(key, token, work);
    else this.clearRetry(key);
  }

  private scheduleRetry(key: string, token: number, work: () => Promise<RefreshResult>): void {
    if (this.timers.has(key)) return;
    const attempt = (this.attempts.get(key) ?? 0) + 1;
    this.attempts.set(key, attempt);
    const base = Math.max(this.debounceMs * 2, 50);
    const delay = Math.min(base * 2 ** (attempt - 1), MAX_RETRY_MS);
    const timer = setTimeout(() => {
      this.timers.delete(key);
      if (!this.isRunning() || this.pending.get(key) !== token) return;
      void this.run(key, token, work);
    }, delay);
    this.timers.set(key, timer);
  }

  private clearRetry(key: string): void {
    const timer = this.timers.get(key);
    if (timer) clearTimeout(timer);
    this.timers.delete(key);
    this.attempts.delete(key);
  }

  private clearRetries(): void {
    for (const timer of this.timers.values()) clearTimeout(timer);
    this.timers.clear();
    this.attempts.clear();
  }
}
