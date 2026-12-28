/** The library's Group by choice, kept on this phone like the other preferences. Who chose None before has Date. */
import { useCallback, useEffect, useRef, useState } from "react";
import { GROUP_OPTIONS, type Grouping, type SourcesLibraryStore } from "@cadenza/app-state";
import { loadChoice, saveChoice } from "../../lib/prefs";
import { STORE_KEYS } from "../../lib/storeKeys";
import { secureStore } from "../../native/secureStore";

const KEY = STORE_KEYS.groupBy;
const CHOICES = GROUP_OPTIONS.map((o) => o.id);

/**
 * The library's store holds the choice while an artifact is open and this screen is gone: back at once, so the order
 * stays. The store hears only a choice that is known, as each new grouping makes the order new.
 */
export function useGroupByPref(library: Pick<SourcesLibraryStore, "grouping" | "setGroupBy">): [Grouping, (g: Grouping) => void] {
  const [groupBy, setGroupBy] = useState<Grouping>((library.grouping as Grouping | undefined) ?? "date");
  const chosen = useRef(library.grouping as Grouping | undefined);

  useEffect(() => {
    if (chosen.current) return library.setGroupBy(chosen.current);
    let live = true;
    void loadChoice(secureStore, KEY, "date", CHOICES).then((v) => {
      if (!live || chosen.current) return;
      chosen.current = v;
      setGroupBy(v);
      library.setGroupBy(v);
    });
    return () => {
      live = false;
    };
  }, [library]);

  const set = useCallback(
    (g: Grouping) => {
      chosen.current = g;
      setGroupBy(g);
      library.setGroupBy(g);
      saveChoice(secureStore, KEY, g);
    },
    [library],
  );

  return [groupBy, set];
}
