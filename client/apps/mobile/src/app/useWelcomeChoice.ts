/** Whether the person chose "Do it later" on the Welcome, kept on this phone so it doesn't show again. */
import { useCallback, useEffect, useState } from "react";
import { loadChoice, saveChoice } from "../lib/prefs";
import { STORE_KEYS } from "../lib/storeKeys";
import { secureStore } from "../native/secureStore";

const KEY = STORE_KEYS.welcome;
const CHOICES = ["show", "later"] as const;

/** [later, chooseLater]: later is undefined while it loads. */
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
