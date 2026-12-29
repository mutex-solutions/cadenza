import { useEffect } from "react";
import type { Services } from "./services.tsx";
import { quietly } from "./staleChunks.ts";
import { hasUnsaved, onUnsaved } from "./unsentWords.ts";

/** Note text that could not be saved, also before the browser was closed, is saved in the background. */
export function useUnsavedCanvases(signedIn: boolean, services: Services): void {
  useEffect(() => {
    if (!signedIn) return;
    let stop: (() => void) | undefined;
    let live = true;
    const load = () => {
      off();
      void quietly(() => import("../features/artifact/editor/saveUnsavedDrafts.ts")).then((m) => {
        if (live) stop = m.saveUnsavedDrafts(services);
      });
    };
    const off = onUnsaved(load);
    if (hasUnsaved()) load();
    return () => {
      live = false;
      off();
      stop?.();
    };
  }, [signedIn, services]);
}
