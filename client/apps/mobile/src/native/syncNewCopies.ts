import { useCallback, useEffect, useState } from "react";
import { syncNewCopiesKey } from "../lib/storeKeys";
import { secureStore } from "./secureStore";

/** A source's Settings → Sharing → Keep new public copies up to date, kept on this phone (off by default, as on the web). */
export function useSyncNewCopies(sourceId: string): [boolean, (on: boolean) => void] {
  const [on, setOn] = useState(false);
  useEffect(() => {
    let live = true;
    setOn(false);
    void secureStore.getItemAsync(syncNewCopiesKey(sourceId)).then(
      (v) => live && setOn(v === "1"),
      () => undefined,
    );
    return () => {
      live = false;
    };
  }, [sourceId]);
  const set = useCallback(
    (v: boolean) => {
      setOn(v);
      void secureStore.setItemAsync(syncNewCopiesKey(sourceId), v ? "1" : "0").catch(() => undefined);
    },
    [sourceId],
  );
  return [on, set];
}
