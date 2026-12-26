// What Recently viewed loses when a person leaves one source of a phone. Apart from the store, so the library's first
// screen doesn't load it.
import { sourceId } from "../sources/address.ts";
import type { RecentStore } from "./store.ts";

/**
 * Drops what was opened on a source, and the links on its address. With no other source signed in, nobody is left whose
 * list this could be: all of it goes.
 */
export function forgetPerson(recent: RecentStore, id: string, othersSignedIn: boolean): void {
  const { entries } = recent.getState();
  const left = othersSignedIn ? entries.filter((e) => e.source !== id && sourceId(e.url) !== id) : [];
  if (left.length < entries.length) recent.restore(left);
}
