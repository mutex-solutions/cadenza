// Star and Unstar tapped again before the server answered: the last tap counts, in whatever order the answers come.
import { ApiError } from "@cadenza/app-transport";

/** How a star ended: the server took it, a later tap replaced it, or it failed. */
export type StarEnd = "taken" | "replaced" | { failed: unknown };

/** What to say when no answer came, so the change may have been made; undefined when the server refused it. */
export function noAnswerText(err: unknown): string | undefined {
  return err instanceof ApiError && err.offline ? err.message : undefined;
}

interface Row {
  taps: number;
  waiting: number;
  /** The last thing the server is known to have, and by which tap. */
  server: { tap: number; on: boolean };
  /** What the row shows. */
  on: boolean;
  /** The last tap failed, so the row shows what the server has. */
  failed: boolean;
}

export class StarTaps {
  private readonly rows = new Map<string, Row>();

  /** A tap; call what it returns with whether the server took it. */
  tap(key: string, on: boolean): (taken: boolean) => { replaced: boolean; on: boolean; settled: boolean } {
    const row = this.rows.get(key) ?? { taps: 0, waiting: 0, server: { tap: 0, on: !on }, on, failed: false };
    this.rows.set(key, row);
    const tap = ++row.taps;
    row.waiting++;
    row.on = on;
    row.failed = false;
    return (taken) => {
      const replaced = tap !== row.taps;
      if (taken && tap > row.server.tap) row.server = { tap, on };
      if (!taken && !replaced) row.failed = true;
      if (row.failed) row.on = row.server.on;
      if (--row.waiting === 0) this.rows.delete(key);
      return { replaced, on: row.on, settled: row.waiting === 0 };
    };
  }
}
