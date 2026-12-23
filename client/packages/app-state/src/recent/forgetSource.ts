// What Recently viewed loses with a source. Apart from the store, so the library's first screen doesn't load it.
import type { RecentStore } from "./store.ts";

/** Drops what was opened on a source removed from this device: it can't open any more. */
export function forgetSource(recent: RecentStore, id: string): void {
  const { entries } = recent.getState();
  const left = entries.filter((e) => e.source !== id);
  if (left.length < entries.length) recent.restore(left);
}
