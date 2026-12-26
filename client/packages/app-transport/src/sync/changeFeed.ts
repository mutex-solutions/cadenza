/** Who hears of the server's changes: the engine's owner through its options, and screens for as long as they show. */
import type { Event as ChangeEvent } from "../api.gen.ts";
import type { SyncOptions } from "./types.ts";

/** Device changes still reach listeners, but affect neither library nor inbox. */
export function deviceChange(kind: string): boolean {
  return kind === "device.changed" || kind === "device.signed_in";
}

export class ChangeFeed {
  private readonly listeners = new Set<(e?: ChangeEvent) => void>();
  constructor(private readonly o: Pick<SyncOptions, "onEvent" | "onResync">) {}

  add(fn: (e?: ChangeEvent) => void): () => void {
    this.listeners.add(fn);
    return () => this.listeners.delete(fn);
  }

  change(e: ChangeEvent): void {
    this.o.onEvent?.(e);
    for (const f of this.listeners) f(e);
  }

  /** Everything was reloaded without reading the changes one by one. */
  resync(): void {
    this.o.onResync?.();
    for (const f of this.listeners) f();
  }
}
