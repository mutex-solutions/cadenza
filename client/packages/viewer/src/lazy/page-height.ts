// How tall the frame of a web page is drawn: it follows what the page reports, within limits, and stops following a
// page that only follows its frame.

/** The lowest and the tallest a page is drawn; a taller one scrolls inside its frame. */
const MIN_HEIGHT = 40;
export const MAX_HEIGHT = 50_000;
/** How often in a row a page may answer a new height with yet another one before it counts as sized by its frame. */
const CHASES = 3;
/** At most this many changes of height in this many milliseconds; later ones wait. */
const CHANGES = 20;
const WINDOW_MS = 10_000;
/** What following one report asks for. */
export interface Step {
  /** The new height of the frame; 0 is the height of the screen part, which the styles know. */
  height?: number;
  /** The height is quiet: the frame can be shown. */
  settled?: boolean;
  /** Too many changes: ask again (flush) in this many milliseconds. */
  wait?: number;
}

/** Follows the heights a frame reports, within limits, and notices a page that only follows its frame. */
export class PageHeight {
  /** The height the frame has now; 0 until it is known. */
  height: number;
  /** The page is sized by its frame, so it keeps the height of the screen part and scrolls inside. */
  fixed = false;
  /** The page is taller than the limit and scrolls inside for the rest. */
  capped = false;
  /** The page is exactly as tall as the frame it was given: most likely a screen of its own, like a mock. */
  filled = false;
  private answered = false;
  private ours = false;
  private chase = 0;
  private times: number[] = [];
  private held: number | undefined;

  constructor(
    screen: number,
    private readonly limit = MAX_HEIGHT,
  ) {
    this.height = screen;
  }

  take(want: unknown, at: unknown, now: number): Step {
    if (this.fixed || typeof want !== "number" || typeof at !== "number" || !Number.isFinite(want) || !Number.isFinite(at)) return {};
    // Until we set a height the frame has the one of the screen part, which changes when the device is turned.
    if (!this.ours) this.height = at;
    // Measured before the frame had the height it has now.
    if (Math.abs(at - this.height) > 1) return {};
    const first = !this.answered;
    this.answered = true;
    this.capped = want > this.limit;
    const next = Math.min(this.limit, Math.max(MIN_HEIGHT, Math.round(want)));
    if (Math.abs(next - this.height) <= 1) {
      this.chase = 0;
      this.held = undefined;
      this.filled = !this.ours;
      return { settled: true };
    }
    // The first measure at a height we set asks for another one: the page follows its frame.
    this.chase = first && this.ours ? this.chase + 1 : 0;
    // Also one that would shrink to nothing or grow past the limit in answer to us.
    if (this.chase >= CHASES || (this.chase > 0 && Math.round(want) !== next)) {
      this.fixed = true;
      this.capped = false;
      this.held = undefined;
      return { height: 0, settled: true };
    }
    this.times = this.times.filter((t) => now - t < WINDOW_MS);
    if (this.times.length >= CHANGES) {
      this.held = next;
      return { wait: (this.times[0] ?? now) + WINDOW_MS - now, settled: true };
    }
    return this.set(next, now);
  }

  /** The page needs a window of its own: it keeps the height of the screen part and scrolls inside. */
  fix(): Step {
    if (this.fixed) return {};
    this.fixed = true;
    this.capped = false;
    this.held = undefined;
    return { height: 0, settled: true };
  }

  /** Applies the height that had to wait. */
  flush(now: number): Step {
    if (this.fixed || this.held === undefined) return {};
    return this.set(this.held, now);
  }

  private set(next: number, now: number): Step {
    this.times.push(now);
    this.height = next;
    this.held = undefined;
    this.answered = false;
    this.filled = false;
    this.ours = true;
    return { height: next };
  }
}
