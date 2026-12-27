/** One message at the bottom of the screen, with Undo when the action can be taken back, or Open for news. */
export interface Toast {
  id: number;
  text: string;
  undo?: (keyboard?: boolean) => void;
  /** Something that happened by itself, not an answer to what you did. */
  news?: boolean;
  open?: () => void;
  openLabel?: string;
  /** How long it stays, when that is not the usual time. */
  ms?: number;
}

/** @internal Exported for its tests. */
export const TOAST_MS = 3400;
/** @internal Exported for its tests. */
export const TOAST_UNDO_MS = 6000;
/** News waits this long for the answer to an Undo, at most. */
const UNDO_ANSWER_MS = 4000;

/**
 * The app's messages. Showing a new one replaces the old, except that news waits while there is an Undo, and comes back
 * after a message that replaced it; ctrl Z runs the last Undo while its message is up.
 */
export class Toaster {
  private current: Toast | null = null;
  private next = 1;
  private waiting: Omit<Toast, "id">[] = [];
  /** Undo was pressed and its answer hasn't shown yet. */
  private undoing = false;
  private timer: ReturnType<typeof setTimeout> | undefined;
  private readonly listeners = new Set<() => void>();

  getState = (): Toast | null => this.current;

  subscribe = (fn: () => void): (() => void) => {
    this.listeners.add(fn);
    return () => this.listeners.delete(fn);
  };

  private emit(): void {
    for (const f of this.listeners) f();
  }

  show(text: string, undo?: Toast["undo"], ms?: number): void {
    if (this.current?.news) this.waiting.unshift(this.current);
    this.put({ text, undo, ms });
  }

  /** Says what happened by itself, with Open when there is something to open, or Undo. */
  news(text: string, open?: Toast["open"], openLabel?: string, undo?: Toast["undo"]): void {
    const t = { text, open, openLabel, undo, news: true };
    if (this.undoing || this.current?.undo || this.current?.openLabel) {
      // Keep each invitation action, but only the latest ordinary news.
      if (!openLabel && !undo) this.waiting = this.waiting.filter((item) => item.openLabel || item.undo);
      this.waiting.push(t);
    } else this.put(t);
  }

  private put(t: Omit<Toast, "id">): void {
    this.undoing = false;
    this.current = { ...t, id: this.next++ };
    this.emit();
    this.hold(false);
  }

  /** Keeps the message up while the pointer or focus is on it; `false` starts the clock again. */
  hold(on: boolean): void {
    if (!this.current) return;
    clearTimeout(this.timer);
    if (on) return;
    const usual = this.current.undo || this.current.open ? TOAST_UNDO_MS : TOAST_MS;
    this.timer = setTimeout(() => this.dismiss(), this.current.ms ?? usual);
  }

  /** The session ended: neither the current message nor waiting news belongs on the next screen. */
  clear(): void {
    this.waiting = [];
    this.dismiss();
  }

  dismiss(): void {
    clearTimeout(this.timer);
    this.undoing = false;
    this.current = null;
    this.emit();
    const news = this.waiting.shift();
    if (news) this.put(news);
  }

  /** Runs the Undo of the message on screen; false when there is none. */
  undo(keyboard = false): boolean {
    const u = this.current?.undo;
    if (!u) return false;
    clearTimeout(this.timer);
    this.undoing = true;
    this.current = null;
    this.emit();
    this.timer = setTimeout(() => this.dismiss(), UNDO_ANSWER_MS);
    u(keyboard);
    return true;
  }
}
