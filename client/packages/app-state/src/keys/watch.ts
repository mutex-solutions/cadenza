/** Reading a list again and again while somebody looks at it. */

const READ_AGAIN_MS = 5_000;

/** A small store both apps' hooks can follow: getState and subscribe. */
export abstract class Watched<State extends { error?: unknown }> {
  private readonly listeners = new Set<() => void>();
  private timer?: ReturnType<typeof setTimeout>;
  private watching = false;
  /** Counts what makes an older answer stale. */
  protected turn = 0;

  protected constructor(
    protected state: State,
    private readonly everyMs = READ_AGAIN_MS,
  ) {}

  readonly subscribe = (tell: () => void): (() => void) => {
    this.listeners.add(tell);
    return () => this.listeners.delete(tell);
  };
  readonly getState = (): State => this.state;

  /** Reads now and from then on. Returns how to stop; an answer that comes later is dropped. */
  start(): () => void {
    this.back();
    return () => this.leave();
  }

  /** The page is hidden, or the app left the front. */
  leave(): void {
    this.watching = false;
    this.turn += 1;
    clearTimeout(this.timer);
  }

  back(): void {
    this.watching = true;
    void this.load();
  }

  /** Reads now. A reading that fails keeps what is on the screen. */
  readonly load = async (): Promise<void> => {
    clearTimeout(this.timer);
    const mine = ++this.turn;
    try {
      const change = await this.read();
      if (mine === this.turn) this.set({ ...change, error: undefined });
    } catch (error) {
      if (mine === this.turn) this.set({ error } as Partial<State>);
    }
    if (this.watching && mine === this.turn) this.timer = setTimeout(() => void this.load(), this.everyMs);
  };

  protected abstract read(): Promise<Partial<State>>;

  protected set(change: Partial<State>): void {
    this.state = { ...this.state, ...change };
    for (const tell of this.listeners) tell();
  }
}
