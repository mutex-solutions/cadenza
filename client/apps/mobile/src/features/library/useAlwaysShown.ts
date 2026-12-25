import { useCallback, useEffect, useMemo, useState } from "react";
import type { SourcesLibraryState } from "@cadenza/app-state";
import { useShell } from "../../app/shell";

interface Shown {
  source: string;
  id: string;
}

/**
 * The artifacts whose row shows whatever is folded: the one open beside the sidebar, and the one Show brought, until
 * you tap a heading or pull to refresh.
 */
export function useAlwaysShown(state: SourcesLibraryState, selected: Shown | null | undefined, toggle: (key: string) => void) {
  const { library } = useShell().sources;
  const [brought, setBrought] = useState<Shown | null>(null);
  const always = useMemo(() => [selected, brought].filter((a) => !!a), [selected, brought]);
  const forget = useCallback(() => setBrought(null), []);
  const fold = useCallback(
    (key: string) => {
      forget();
      toggle(key);
    },
    [forget, toggle],
  );
  // Again once its row loads or leaves, after each new order and when its server is back.
  const its = state.libs.find((l) => l.source.id === selected?.source);
  const here = !!its?.items.some((i) => i.id === selected?.id);
  const turn = its?.view?.turn;
  const reachable = its?.reachable;
  useEffect(() => {
    if (selected) library.reveal(selected.source, selected.id);
  }, [library, selected, here, turn, reachable]);
  /** The New button: makes the order new and gives the newest artifact, to bring into view. */
  const showNew = () => {
    const row = library.showNew();
    if (row) setBrought(row);
    return row;
  };
  return { always, fold, showNew, forget };
}
