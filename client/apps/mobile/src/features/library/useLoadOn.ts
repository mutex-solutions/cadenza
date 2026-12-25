import { useEffect, useRef } from "react";
import { endsRecent, type SourceLibrary } from "@cadenza/app-state";

/** Half a screen from the end counts as there, as for the list itself. */
export const NEAR_END = 0.5;

/**
 * The list asks for the next page only when its height changed, and a page can land in folded sessions and add no row.
 * While the end is near, this asks that source for the next one then, as long as recent work can follow. Older work
 * waits for you, and so does a source whose page failed. Nothing loads while the list is not `shown`.
 */
export function useLoadOn(libs: readonly SourceLibrary[], o: { rows: number; shown: boolean; loadMore: (sourceId: string) => void }) {
  const { rows, shown, loadMore } = o;
  const at = useRef({ y: 0, height: 0, content: 0 }).current;
  const last = useRef({ libs, rows });
  useEffect(() => {
    const before = last.current;
    last.current = { libs, rows };
    if (before.libs === libs || before.rows !== rows || !shown || !at.height) return;
    if (at.content - at.y - at.height > NEAR_END * at.height) return;
    for (const l of libs) {
      const had = before.libs.find((x) => x.source.id === l.source.id)?.view?.next;
      if (l.view?.next !== had && l.reachable && l.view && endsRecent(l.view, Date.now())) loadMore(l.source.id);
    }
  });
  return {
    onScroll: (y: number) => {
      at.y = y;
    },
    onLayout: (height: number) => {
      at.height = height;
    },
    onContentSize: (height: number) => {
      at.content = height;
    },
  };
}
