/** A tiny version store: bumps after a draft is saved, discarded or published so the library refetches its draft rows. */
import { useSyncExternalStore } from "react";

let version = 0;
const listeners = new Set<() => void>();

export function draftsChanged(): void {
  version += 1;
  for (const f of listeners) f();
}

/** Changes whenever drafts change; useDrafts lists it as a dependency. */
export function useDraftsVersion(): number {
  return useSyncExternalStore(
    (f) => {
      listeners.add(f);
      return () => listeners.delete(f);
    },
    () => version,
  );
}
