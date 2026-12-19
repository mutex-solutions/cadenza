import { useCallback, useEffect, useState } from "react";
import { reloadAppAsync } from "expo";
import { DEFAULT_LOOK, readLookPrefs, type LookPrefs } from "../lib/palette";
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

/**
 * The chosen Style, colour scheme and font pair, kept on this phone; setting
 * part of it keeps the rest. A new font pair restarts the app, since every
 * style sheet takes its fonts as the app starts.
 */
export function useLook(): [LookPrefs, (l: Partial<LookPrefs>) => void] {
  const [value, setValue] = useState<LookPrefs>(DEFAULT_LOOK);
  useEffect(() => {
    void secureStore.getItemAsync(STORE_KEYS.look).then(
      (v) => v && setValue(readLookPrefs(v)),
      () => undefined,
    );
  }, []);
  const set = useCallback((l: Partial<LookPrefs>) => {
    setValue((was) => {
      const next = { ...was, ...l };
      const restart = next.font !== was.font;
      void secureStore
        .setItemAsync(STORE_KEYS.look, JSON.stringify(next))
        .then(() => (restart ? reloadAppAsync("font pair") : undefined))
        .catch(() => undefined);
      return next;
    });
  }, []);
  return [value, set];
}
