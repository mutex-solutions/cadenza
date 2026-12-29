import { useCallback, useSyncExternalStore } from "react";
import { useShell } from "../../app/shell";

const NONE = {};

/**
 * The sources whose server doesn't answer the app's own questions for changes, by id. They are asked all the time while
 * the app is on screen, so this is known without a pull, and nothing is asked for it.
 */
export function useLostSources(): string[] {
  const conns = useShell().sources.conns ?? NONE;
  const subscribe = useCallback(
    (changed: () => void) => {
      const stops = Object.values(conns).map((c) => c.sync.subscribe(changed));
      return () => stops.forEach((stop) => stop());
    },
    [conns],
  );
  const ids = useSyncExternalStore(subscribe, () =>
    Object.entries(conns)
      .filter(([, c]) => c.sync.getState().connection === "offline")
      .map(([id]) => id)
      .join("\n"),
  );
  return ids ? ids.split("\n") : [];
}
