/** One message at the bottom of the screen, with Undo when the action can be taken back. */
export interface Toast {
  id: number;
  text: string;
  undo?: (keyboard?: boolean) => void;
  /** How long it stays, when that is not the usual time. */
  ms?: number;
}

/** @internal Exported for its tests. */
export const TOAST_MS = 3400;
/** @internal Exported for its tests. */
export const TOAST_UNDO_MS = 6000;

/**
 * The app's messages. Showing a new one replaces the old; ctrl Z runs the
 * last Undo while its message is up.
 */
export class Toaster {
  private current: Toast | null = null;
  private next = 1;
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
    clearTimeout(this.timer);
    this.current = { id: this.next++, text, undo, ms };
    this.emit();
    this.hold(false);
  }

  /** Keeps the message up while the pointer or focus is on it; `false` starts the clock again. */
  hold(on: boolean): void {
    clearTimeout(this.timer);
    if (!on && this.current)
      this.timer = setTimeout(() => this.dismiss(), this.current.ms ?? (this.current.undo ? TOAST_UNDO_MS : TOAST_MS));
  }

  dismiss(): void {
    clearTimeout(this.timer);
    this.current = null;
    this.emit();
  }

  /** Runs the Undo of the message on screen; false when there is none. */
  undo(keyboard = false): boolean {
    const u = this.current?.undo;
    if (!u) return false;
    this.dismiss();
    u(keyboard);
    return true;
  }
}
