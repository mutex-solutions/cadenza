import type { RefObject } from "react";
import type { FlatList, FlatListProps } from "react-native";
import type { LibraryRow, SourceLibrary } from "@cadenza/app-state";
import { useBringIntoView } from "./useBringIntoView";
import { useLoadOn } from "./useLoadOn";
import { useOpenedRow } from "./useOpenedRow";
import { useScrollKeep, type ScrollKeep } from "./useScrollKeep";

interface Options {
  rows: readonly LibraryRow[];
  libs: readonly SourceLibrary[];
  keep?: ScrollKeep;
  /** The rows are on screen, not Recently viewed in their place. */
  shown: boolean;
  loadMore: (sourceId: string) => void;
}

type Events = Pick<
  FlatListProps<LibraryRow>,
  | "onScroll"
  | "onScrollBeginDrag"
  | "onTouchStart"
  | "onLayout"
  | "onContentSizeChange"
  | "onScrollToIndexFailed"
  | "initialNumToRender"
  | "scrollEventThrottle"
>;

/** Everything that depends on where the library list is: coming back to a place and a row, bringing one into view, loading on. */
export function useListPlace(list: RefObject<FlatList<LibraryRow> | null>, { rows, libs, keep, shown, loadMore }: Options) {
  const kept = useScrollKeep(list, keep);
  const back = useOpenedRow(keep);
  const into = useBringIntoView(list, rows);
  const on = useLoadOn(libs, { rows: rows.length, shown, loadMore });
  // You took over: the list stays where you put it.
  const touched = () => {
    kept.stop();
    back.stop();
    into.stop();
  };
  /** Where the list is now: also told by a scroll that stopped, which the list's own reports can miss after a fast fling. */
  const stoppedAt = (y: number) => {
    kept.onScroll(y);
    on.onScroll(y);
  };
  const events: Events = {
    onScroll: ({ nativeEvent: { contentOffset } }) => stoppedAt(contentOffset.y),
    onScrollBeginDrag: touched,
    onTouchStart: touched,
    onLayout: ({ nativeEvent: { layout } }) => {
      on.onLayout(layout.height);
      kept.onLayout(layout.height);
    },
    onContentSizeChange: (_, height) => {
      on.onContentSize(height);
      kept.onContentSize(height);
      back.onDrawn();
      into.onDrawn();
    },
    onScrollToIndexFailed: into.onFailed,
    initialNumToRender: kept.firstRows,
    scrollEventThrottle: 200,
  };
  return { back, bring: into.bring, events, stoppedAt };
}
