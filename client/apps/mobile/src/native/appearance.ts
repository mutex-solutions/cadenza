import { useCallback, useEffect, useState } from "react";
import type { Appearance } from "../theme";
import { STORE_KEYS } from "../lib/storeKeys";
import { secureStore } from "./secureStore";

const KEY = STORE_KEYS.appearance;

function isAppearance(v: string | null): v is Appearance {
  return v === "auto" || v === "light" || v === "dark";
}

/** The chosen appearance (Auto, Light, Dark), kept on this phone. */
export function useAppearance(): [Appearance, (a: Appearance) => void] {
  const [value, setValue] = useState<Appearance>("auto");
  useEffect(() => {
    void secureStore.getItemAsync(KEY).then(
      (v) => isAppearance(v) && setValue(v),
      () => undefined,
    );
  }, []);
  const set = useCallback((a: Appearance) => {
    setValue(a);
    void secureStore.setItemAsync(KEY, a).catch(() => undefined);
  }, []);
  return [value, set];
}
