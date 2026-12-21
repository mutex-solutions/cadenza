import { useCallback, useEffect, useState } from "react";
import { STORE_KEYS } from "../lib/storeKeys";
import { secureStore } from "./secureStore";

/**
 * Where a source's choice is kept: one key per source, in the characters a secure store key allows.
 * @internal Exported for its tests.
 */
export function syncNewCopiesKey(sourceId: string): string {
  return `${STORE_KEYS.syncNewCopies}.${sourceId.replace(/[^A-Za-z0-9._-]/g, "_")}`;
}

/** A source's Settings → Sharing → Keep new public copies in sync, kept on this phone (off by default, as on the web). */
export function useSyncNewCopies(sourceId: string): [boolean, (on: boolean) => void] {
  const [on, setOn] = useState(false);
  const key = syncNewCopiesKey(sourceId);
  useEffect(() => {
    let live = true;
    setOn(false);
    void secureStore.getItemAsync(key).then(
      (v) => live && setOn(v === "1"),
      () => undefined,
    );
    return () => {
      live = false;
    };
  }, [key]);
  const set = useCallback(
    (v: boolean) => {
      setOn(v);
      void secureStore.setItemAsync(key, v ? "1" : "0").catch(() => undefined);
    },
    [key],
  );
  return [on, set];
}
