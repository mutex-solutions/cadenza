/** The library's Group by choice, kept on this phone like the other preferences. */
import { useCallback, useEffect, useRef, useState } from "react";
import { GROUP_OPTIONS, type GroupBy } from "@cadenza/app-state";
import { loadChoice, saveChoice } from "../../lib/prefs";
import { STORE_KEYS } from "../../lib/storeKeys";
import { secureStore } from "../../native/secureStore";

const KEY = STORE_KEYS.groupBy;
const CHOICES = GROUP_OPTIONS.map((o) => o.id);

export function useGroupByPref(): [GroupBy, (g: GroupBy) => void] {
  const [groupBy, setGroupBy] = useState<GroupBy>("machine");
  const chosen = useRef(false);

  useEffect(() => {
    let live = true;
    void loadChoice(secureStore, KEY, "machine", CHOICES).then((v) => {
      if (live && !chosen.current && v !== "machine") setGroupBy(v);
    });
    return () => {
      live = false;
    };
  }, []);

  const set = useCallback((g: GroupBy) => {
    chosen.current = true;
    setGroupBy(g);
    saveChoice(secureStore, KEY, g);
  }, []);

  return [groupBy, set];
}
