// Whether a sheet or panel lies over the app: a message at the bottom is under it then.
import { useEffect } from "react";

let open = 0;
const listeners = new Set<() => void>();

export const sheetsOpen = {
  any: (): boolean => open > 0,
  /** Calls f when the last one closed. Returns the unsubscribe. */
  onClosed(f: () => void): () => void {
    listeners.add(f);
    return () => void listeners.delete(f);
  },
};

/** For whatever draws a Modal. */
export function useSheetOpen(visible: boolean): void {
  useEffect(() => {
    if (!visible) return undefined;
    open++;
    return () => {
      open--;
      if (!open) for (const f of listeners) f();
    };
  }, [visible]);
}
