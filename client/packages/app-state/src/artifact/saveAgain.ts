// Saving once more after a save that failed for want of a connection: when the live updates are connected again, and
// after pauses that grow, since a server can fail while the connection stays.
import type { SyncState } from "@cadenza/app-transport";
import { SaveRetries } from "../retry.ts";
import { canSaveLater } from "./drafts.ts";

/** The part of the sync engine that says whether the server can be reached. */
export interface Connection {
  getState(): Pick<SyncState, "connection">;
  subscribe(f: () => void): () => void;
}

const FIRST_PAUSE_MS = 5_000;
const LAST_PAUSE_MS = 60_000;

const up = (c: Connection) => ["live", "polling"].includes(c.getState().connection);

export class SaveAgain {
  private stopped = false;
  private pause = FIRST_PAUSE_MS;
  /** Knows until when the server takes no save. */
  private readonly retries = new SaveRetries();
  private timer: ReturnType<typeof setTimeout> | undefined;
  private wasUp: boolean;
  private readonly unsubscribe: () => void;

  /** again saves; it calls failed or saved with what came of it. */
  constructor(
    connection: Connection,
    private readonly again: () => void,
    /** Also when the connection is back and no save failed: something may wait that nobody here knows of. */
    private readonly always = false,
  ) {
    this.wasUp = up(connection);
    this.unsubscribe = connection.subscribe(() => {
      const back = !this.wasUp && up(connection);
      this.wasUp = up(connection);
      if (back && !this.wait(0) && (this.always || this.timer !== undefined)) this.run();
    });
  }

  /** How long a save that is due in ms waits: longer when the server asked for more. */
  wait(ms: number): number {
    return this.retries.pause(ms, Date.now());
  }

  /** A save failed: another follows if it can go through later, never before the server takes one again. */
  failed(e: unknown): void {
    this.cancel();
    if (this.stopped || !canSaveLater(e)) return;
    this.timer = setTimeout(() => this.run(), this.retries.failed(e, Date.now(), this.pause));
    this.pause = Math.min(this.pause * 2, LAST_PAUSE_MS);
  }

  /** Nothing is left to save. */
  saved(): void {
    this.cancel();
    this.pause = FIRST_PAUSE_MS;
    this.retries.over();
  }

  stop(): void {
    this.stopped = true;
    this.cancel();
    this.unsubscribe();
  }

  private cancel(): void {
    clearTimeout(this.timer);
    this.timer = undefined;
  }

  private run(): void {
    this.cancel();
    this.again();
  }
}
