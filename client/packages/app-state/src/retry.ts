import { ApiError } from "@cadenza/app-transport";

const FIRST_MS = 2000;
const MAX_MS = 30_000;

/** The wait before try n (0-based) at reaching an offline source: 2 s, 4 s, 8 s, 16 s, then every 30 s. Longer
 *  when its last answer, e, asked for more. */
export function retryDelay(attempt: number, e?: unknown): number {
  return nextTryIn(e, Math.min(FIRST_MS * 2 ** Math.max(0, attempt), MAX_MS));
}

/** The wait before asking again by itself: ms, or longer when the server said that it takes no more for a while. */
export function nextTryIn(e: unknown, ms: number): number {
  return Math.max(ms, (e instanceof ApiError ? (e.retryAfter ?? 0) : 0) * 1000);
}

/** When a save goes again: by itself after longer and longer waits, and never before the server takes one again, also
 *  when somebody types on meanwhile. */
export class SaveRetries {
  private tries = 0;
  private until = 0;
  private asked = 0;

  /** A save failed with e: the wait before the next try. */
  failed(e: unknown, now: number, ms = retryDelay(this.tries++)): number {
    this.asked = nextTryIn(e, 0);
    this.until = now + this.asked;
    return nextTryIn(e, ms);
  }

  /** The wait after typing, usually ms. */
  pause(ms: number, now: number): number {
    // Never longer than the server asked for, also when somebody sets the clock back.
    return Math.max(ms, Math.min(this.until - now, this.asked));
  }

  /** The server answered. */
  over(): void {
    this.tries = this.until = 0;
  }
}

interface Timers {
  setTimer: (f: () => void, ms: number) => unknown;
  clearTimer: (t: unknown) => void;
}

/** Called through functions: a browser's own timers refuse to be methods of something else. */
const PAGE: Timers = {
  setTimer: (f, ms) => setTimeout(f, ms),
  clearTimer: (t) => clearTimeout(t as ReturnType<typeof setTimeout>),
};

/** Tells when a note's text is kept here and its send still has no answer: the page then says where the words are, not
 *  "Saving…". */
export class SlowSend {
  /** A little over five seconds: a send that takes five on a slow line ends without another word in between. */
  static readonly AFTER_MS = 6_000;
  /** The send under way has had no answer for AFTER_MS. */
  on = false;
  private timer: unknown;

  constructor(
    /** Told once for each send that becomes slow. */
    private readonly tell: () => void,
    private readonly timers: Timers = PAGE,
  ) {}

  /** A text is to go out: the wait counts from here, also while something else still asks the server. */
  begin(): void {
    if (this.on) return;
    this.timer ??= this.timers.setTimer(() => {
      this.on = true;
      this.tell();
    }, SlowSend.AFTER_MS);
  }

  /** Counts for as long as the send takes; the answer, whatever it is, ends it. */
  async during(send: () => Promise<void>): Promise<void> {
    this.begin();
    try {
      await send();
    } finally {
      this.end();
    }
  }

  end(): void {
    this.timers.clearTimer(this.timer);
    this.timer = undefined;
    this.on = false;
  }
}
