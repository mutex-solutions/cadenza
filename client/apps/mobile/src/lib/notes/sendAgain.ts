// When an open note asks its source once more after it was away.
import { SaveRetries } from "@cadenza/app-state";
import type { SessionDeps } from "./sessionState";

export class SendAgain {
  /** Apart from the pause after typing. */
  private timer: unknown;
  private readonly retries = new SaveRetries();

  constructor(
    private readonly d: Pick<SessionDeps, "now" | "setTimer" | "clearTimer">,
    private readonly ask: () => void,
  ) {}

  /** Asks after a pause, which grows with each try and is never shorter than the source asked for. open: somebody waits. */
  after(e: unknown, open: boolean): void {
    this.d.clearTimer(this.timer);
    const delay = this.retries.failed(e, this.d.now());
    if (open) this.timer = this.d.setTimer(this.ask, delay);
  }

  /** The wait before a send, usually ms: longer when the source takes no more for a while. */
  pause(ms = 0): number {
    return this.retries.pause(ms, this.d.now());
  }

  /** The source answered, or nobody waits for it here any more. */
  over(): void {
    this.d.clearTimer(this.timer);
    this.timer = undefined;
    this.retries.over();
  }
}
