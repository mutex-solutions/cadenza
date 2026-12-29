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
