/**
 * Who hears of the server's changes: the engine's owner through its options, what is kept here of an artifact read on
 * another device, and screens for as long as they show.
 */
import type { Event as ChangeEvent } from "../api.gen.ts";
import { readArtifact } from "./deviceChange.ts";
import type { SyncOptions } from "./types.ts";

export { deviceChange } from "./deviceChange.ts";

/**
 * The thread to read again after a change, "" for none. Where you stand with somebody else's artifact changed, or you
 * left it on another device: closed to you, it and its saved copy go.
 */
export function changedThread(e: ChangeEvent): string {
  return e.thread || (e.kind === "shared.changed" || e.kind === "share.decided" ? (e.ref ?? "") : "");
}

export class ChangeFeed {
  private readonly listeners = new Set<(e?: ChangeEvent) => void>();
  constructor(
    private readonly o: Pick<SyncOptions, "onEvent" | "onResync">,
    private readonly read: (id: string, at: number) => void,
  ) {}

  add(fn: (e?: ChangeEvent) => void): () => void {
    this.listeners.add(fn);
    return () => this.listeners.delete(fn);
  }

  change(e: ChangeEvent): void {
    this.o.onEvent?.(e);
    const read = readArtifact(e);
    // Only marks go: no screen has anything to ask again.
    if (read) return this.read(read, e.at);
    for (const f of this.listeners) f(e);
  }

  /** Everything was reloaded without reading the changes one by one. */
  resync(): void {
    this.o.onResync?.();
    for (const f of this.listeners) f();
  }
}
