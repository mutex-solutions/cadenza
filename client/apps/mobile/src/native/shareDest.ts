import { useCallback, useEffect, useState } from "react";
import { shareDestKey } from "../lib/storeKeys";
import { secureStore } from "./secureStore";

/**
 * Where Share made or copied a link last for a source, kept on this phone: what it was when Share opened, and a
 * way to remember the next one. The value stays put while the sheet is open, so the card it starts on doesn't move.
 */
export function useShareDest(sourceId: string): [string, (dest: string) => void] {
  const [last, setLast] = useState("");
  useEffect(() => {
    let live = true;
    void secureStore.getItemAsync(shareDestKey(sourceId)).then(
      (v) => live && setLast(v ?? ""),
      () => undefined,
    );
    return () => {
      live = false;
    };
  }, [sourceId]);
  const remember = useCallback(
    (dest: string) => void secureStore.setItemAsync(shareDestKey(sourceId), dest).catch(() => undefined),
    [sourceId],
  );
  return [last, remember];
}
