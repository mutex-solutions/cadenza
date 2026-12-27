/** A tiny version store: bumps after a draft is saved, discarded or published so the library refetches its draft rows. */
import { useSyncExternalStore } from "react";

let version = 0;
const listeners = new Set<() => void>();

export function draftsChanged(): void {
  version += 1;
  for (const f of listeners) f();
}

const listen = (f: () => void) => {
  listeners.add(f);
  return () => listeners.delete(f);
};

export function useDraftsVersion(): number {
  return useSyncExternalStore(listen, () => version);
}

interface Counted {
  /** All of them, searched or not. */
  all: number;
  q: string;
  /** How many of them the list shows for q. */
  found: number;
}
const counted = new Map<object, Counted>();
const sum = (n: (c: Counted) => number) => [...counted.values()].reduce((all, c) => all + n(c), 0);

/** Says how many drafts a server's list has, or that it is gone: the library's own count has only what has a version. */
export function countDrafts(client: object, now?: Counted): void {
  if (now) counted.set(client, now);
  else counted.delete(client);
  for (const f of listeners) f();
}

export function useDraftCount(): number {
  return useSyncExternalStore(listen, () => sum((c) => c.all));
}

export function useDraftsFound(q: string): number {
  return useSyncExternalStore(listen, () => sum((c) => (q && c.q === q ? c.found : 0)));
}
