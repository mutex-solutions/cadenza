import { useRef, useState, type RefObject } from "react";
import type { FlatList, FlatListProps, LayoutChangeEvent } from "react-native";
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
  | "maintainVisibleContentPosition"
>;

const HOLD = { minIndexForVisible: 0 };

/**
 * A row that comes in above the ones you read doesn't push them down. Only once the list's head is out of sight: with
 * the head on screen, rows that change under it would scroll it away, and the search box with it.
 */
function useHeld(start: number) {
  const [held, setHeld] = useState(start > 0);
  const head = useRef<number>(undefined);
  const at = useRef(start);
  const look = () => setHeld(head.current !== undefined ? at.current >= head.current : at.current > 0);
  return {
    held: held ? HOLD : undefined,
    onScroll: (y: number) => {
      at.current = y;
      look();
    },
    onHead: (e: LayoutChangeEvent) => {
      head.current = e.nativeEvent.layout.height;
      look();
    },
  };
}

/** Everything that depends on where the library list is: coming back to a place and a row, bringing one into view, loading on. */
export function useListPlace(list: RefObject<FlatList<LibraryRow> | null>, { rows, libs, keep, shown, loadMore }: Options) {
  const kept = useScrollKeep(list, keep);
  const back = useOpenedRow(keep);
  const into = useBringIntoView(list, rows);
  const on = useLoadOn(libs, { rows: rows.length, shown, loadMore });
  const place = useHeld(keep?.current ?? 0);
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
    place.onScroll(y);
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
    maintainVisibleContentPosition: place.held,
  };
  return { back, bring: into.bring, events, stoppedAt, onHead: place.onHead };
}
