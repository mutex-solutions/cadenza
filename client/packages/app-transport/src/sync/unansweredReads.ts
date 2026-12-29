import { ApiError, endpointOf } from "../client.ts";
import type { AskedReads } from "./noting.ts";

/**
 * Reads of screens that were asked for before the server was heard and got no answer. The live connection may open at its
 * first try right after one, so nothing else would tell its screen to read again.
 */
export class UnansweredReads {
  /** How often all screens were told to read again: that also replaces what they had asked for before. */
  private tells = 0;

  /** failed: called for each such read, also for one that fails only later. */
  constructor(
    private readonly reads: AskedReads = {},
    private readonly failed: () => void,
  ) {}

  /** The server answers. From now on nothing is noted, so a read that fails again is not asked for without end. */
  heard(): void {
    const { tells } = this;
    const { asked = [] } = this.reads;
    this.reads.asked = undefined;
    for (const [name, answer] of asked) {
      if (endpointOf(name).method !== "GET") continue;
      answer.catch((e: unknown) => {
        if (e instanceof ApiError && e.offline && tells === this.tells) this.failed();
      });
    }
  }

  told(): void {
    this.tells++;
    this.reads.asked = undefined;
  }
}
