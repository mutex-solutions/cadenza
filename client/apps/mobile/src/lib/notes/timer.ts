// One thing an open note does later.
import type { SessionDeps } from "./sessionState";

export class Timer {
  private t: unknown;

  constructor(private readonly d: Pick<SessionDeps, "setTimer" | "clearTimer">) {}

  /** Set, and not stopped since: also once it did its thing. */
  get on(): boolean {
    return this.t !== undefined;
  }

  /** In place of the one before. */
  set(f: () => void, ms: number): void {
    this.d.clearTimer(this.t);
    this.t = this.d.setTimer(f, ms);
  }

  /** Later edits don't put it off. */
  once(f: () => void, ms: number): void {
    if (this.on) return;
    this.set(() => {
      this.stop();
      f();
    }, ms);
  }

  stop(): void {
    this.d.clearTimer(this.t);
    this.t = undefined;
  }
}
