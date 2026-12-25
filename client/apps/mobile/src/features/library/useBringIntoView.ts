import { useCallback, useEffect, useRef, useState, type RefObject } from "react";
import type { LibraryRow } from "@cadenza/app-state";

interface List {
  scrollToIndex: (p: { index: number; viewPosition?: number; animated?: boolean }) => void;
  scrollToOffset: (p: { offset: number; animated?: boolean }) => void;
}

/** Where a row brought into view sits: a little below the top, so its heading shows too. */
const PLACE = 0.25;
const TRIES = 5;

/**
 * Scrolls the library to one artifact once its row is in the list. Rows far down have no measured place yet: the list
 * goes as near as it can guess, and tries again when it has drawn more. A row that isn't listed any more has no
 * place: then the list goes to the top.
 */
export function useBringIntoView(list: RefObject<List | null>, rows: readonly LibraryRow[]) {
  const [target, setTarget] = useState<{ source: string; id: string } | null>(null);
  const tries = useRef(0);
  const index = target ? rows.findIndex((r) => r.kind === "item" && r.sourceId === target.source && r.item.id === target.id) : -1;
  const missed = useRef(false);
  useEffect(() => {
    if (!target) return;
    if (index < 0) {
      list.current?.scrollToOffset({ offset: 0, animated: true });
      setTarget(null);
      return;
    }
    missed.current = false;
    list.current?.scrollToIndex({ index, viewPosition: PLACE, animated: true });
    if (!missed.current) setTarget(null);
  }, [target, index, list]);
  return {
    bring: useCallback((t: { source: string; id: string }) => {
      tries.current = 0;
      setTarget(t);
    }, []),
    /** The list doesn't know the row's place yet. */
    onFailed: useCallback(
      (info: { index: number; averageItemLength: number }) => {
        missed.current = true;
        list.current?.scrollToOffset({ offset: info.index * info.averageItemLength, animated: false });
      },
      [list],
    ),
    /** More rows were drawn: try again, a few times at most. */
    onDrawn: useCallback(() => {
      if (missed.current) setTarget((t) => (t && tries.current++ < TRIES ? { ...t } : null));
    }, []),
    /** You took over: stop. */
    stop: useCallback(() => setTarget(null), []),
  };
}
