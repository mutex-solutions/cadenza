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

let found = { q: "", n: 0 };

/** Says how many drafts the list shows for a search: the library's own count has only what has a version. */
export function draftsFound(q: string, n: number): void {
  found = { q, n };
  for (const f of listeners) f();
}

export function useDraftsFound(q: string): number {
  return useSyncExternalStore(listen, () => (q && found.q === q ? found.n : 0));
}
