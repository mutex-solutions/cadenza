/** Keyed debouncing: work queued under one key runs once, after the last request settles. */
export class Debouncer {
  private timers = new Map<string, ReturnType<typeof setTimeout>>();

  /** @param shouldRun checked when the timer fires, e.g. whether the engine is still running. */
  constructor(
    private delayMs: number,
    private shouldRun: () => boolean,
  ) {}

  run(key: string, f: () => unknown): void {
    const old = this.timers.get(key);
    if (old) clearTimeout(old);
    this.timers.set(
      key,
      setTimeout(() => {
        this.timers.delete(key);
        if (this.shouldRun()) void f();
      }, this.delayMs),
    );
  }

  cancelAll(): void {
    for (const t of this.timers.values()) clearTimeout(t);
    this.timers.clear();
  }
}
