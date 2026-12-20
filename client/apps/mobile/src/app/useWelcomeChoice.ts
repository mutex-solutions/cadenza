import { useCallback, useEffect, useState } from "react";
import { loadChoice, saveChoice } from "../lib/prefs";
import { STORE_KEYS } from "../lib/storeKeys";
import { secureStore } from "../native/secureStore";

const KEY = STORE_KEYS.welcome;
const CHOICES = ["show", "later"] as const;

/** [later, chooseLater]: whether Do it later was chosen on the Welcome (undefined while loading), kept on this phone. */
export function useWelcomeChoice(): [boolean | undefined, () => void] {
  const [later, setLater] = useState<boolean | undefined>(undefined);

  useEffect(() => {
    let live = true;
    void loadChoice(secureStore, KEY, "show", CHOICES).then((v) => {
      if (live) setLater((was) => was ?? v === "later");
    });
    return () => {
      live = false;
    };
  }, []);

  const chooseLater = useCallback(() => {
    setLater(true);
    saveChoice(secureStore, KEY, "later");
  }, []);

  return [later, chooseLater];
}
