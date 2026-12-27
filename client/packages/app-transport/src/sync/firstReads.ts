/** Establish a position in the change log before screens read, once per sign-in, not on resume. */
export class FirstReads {
  private after = 0;
  private resume?: () => void;

  constructor(private running: () => boolean) {}

  /** Web: the sign-in check preceded the library and says where replay can start. */
  followFrom(after: number): void {
    if (!this.running() && Number.isSafeInteger(after) && after > 0) this.after = after;
  }

  take(): number {
    const after = this.after;
    this.after = 0;
    return after;
  }

  /** Phone: let the first poll find the position before any screen reads. */
  hold(): () => Promise<void> {
    const ready = new Promise<void>((resolve) => {
      this.resume = resolve;
    });
    return async () => {
      if (!this.resume) return;
      // Child effects can ask just before the parent starts following the source.
      if (!this.running()) await Promise.resolve();
      if (!this.running()) this.release();
      await ready;
    };
  }

  /** True only if no screen could have read before this point. */
  release(): boolean {
    if (!this.resume) return false;
    this.resume();
    this.resume = undefined;
    return true;
  }

  stop(): void {
    this.after = 0;
    this.release();
  }
}
