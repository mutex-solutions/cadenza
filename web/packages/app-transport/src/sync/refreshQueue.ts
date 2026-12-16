/** Debounced, retried refreshes keyed by what they refresh. */
import { Debouncer } from "./debouncer.ts";

const MAX_RETRY_MS = 60_000;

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

  /** Queues work under key after the debounce delay; a newer schedule replaces the old one. */
  schedule(key: string, work: () => Promise<boolean>): void {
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

  private async run(key: string, token: number, work: () => Promise<boolean>): Promise<void> {
    this.clearRetry(key);
    let ok = false;
    try {
      ok = await work();
    } catch {
      ok = false;
    }
    if (ok) {
      if (this.pending.get(key) === token) this.pending.delete(key);
      this.clearRetry(key);
      this.onDone();
    } else if (this.isRunning() && this.pending.get(key) === token) {
      this.scheduleRetry(key, token, work);
    }
  }

  private scheduleRetry(key: string, token: number, work: () => Promise<boolean>): void {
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
