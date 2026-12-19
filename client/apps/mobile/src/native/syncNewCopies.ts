import { useCallback, useEffect, useState } from "react";
import { STORE_KEYS } from "../lib/storeKeys";
import { secureStore } from "./secureStore";

/** Settings → Public copies → Keep new public copies in sync, kept on this phone (off by default, as on the web). */
export function useSyncNewCopies(): [boolean, (on: boolean) => void] {
  const [on, setOn] = useState(false);
  useEffect(() => {
    void secureStore.getItemAsync(STORE_KEYS.syncNewCopies).then(
      (v) => setOn(v === "1"),
      () => undefined,
    );
  }, []);
  const set = useCallback((v: boolean) => {
    setOn(v);
    void secureStore.setItemAsync(STORE_KEYS.syncNewCopies, v ? "1" : "0").catch(() => undefined);
  }, []);
  return [on, set];
}
