import { useEffect } from "react";
import type { SourcesLibraryStore } from "@cadenza/app-state";
import { retryDelay } from "../lib/retry";

type Library = Pick<SourcesLibraryStore, "getState" | "subscribe" | "reload">;

/**
 * Tries again, with backoff, to reach each signed-in source the library
 * couldn't, so a server that comes back shows again without a pull to
 * refresh (QA F12). A source that answers starts over from the first wait.
 */
export function useOfflineRetry(library: Library): void {
  useEffect(() => {
    const attempts = new Map<string, number>();
    const timers = new Map<string, ReturnType<typeof setTimeout>>();
    let live = true;
    const check = () => {
      if (!live) return;
      const down = new Set(
        library
          .getState()
          .libs.filter((l) => l.signedIn && !l.reachable)
          .map((l) => l.source.id),
      );
      for (const [id, t] of timers) {
        if (down.has(id)) continue;
        clearTimeout(t);
        timers.delete(id);
      }
      for (const id of attempts.keys()) if (!down.has(id)) attempts.delete(id);
      for (const id of down) {
        if (timers.has(id)) continue;
        const n = attempts.get(id) ?? 0;
        timers.set(
          id,
          setTimeout(() => {
            timers.delete(id);
            attempts.set(id, n + 1);
            void library.reload(id).finally(check);
          }, retryDelay(n)),
        );
      }
    };
    const unsubscribe = library.subscribe(check);
    check();
    return () => {
      live = false;
      unsubscribe();
      timers.forEach((t) => clearTimeout(t));
    };
  }, [library]);
}
