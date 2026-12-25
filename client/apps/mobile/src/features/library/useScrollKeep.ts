// The library comes back where you left it: the screen around it keeps the offset while an artifact is open.
import { useRef, type RefObject } from "react";

/** Where the library list was scrolled to, held by the screen that outlives it. */
export interface ScrollKeep {
  current: number;
  /** The row that was opened, for a screen reader to come back to. */
  opened?: string;
}

interface Scrollable {
  scrollToOffset: (p: { offset: number; animated?: boolean }) => void;
}

/** No row is shorter than this, so this many rows per kept point always reach the kept place. */
const ROW_MIN = 56;
const FIRST_ROWS = 10;
const FIRST_ROWS_MAX = 80;

/**
 * Remembers the offset as you scroll and scrolls back to it once the rows are laid out. The first render covers the
 * kept place when it can; past that, rows render in batches, so it moves as far as the content allows each time it
 * grows, until it reaches the kept place or you touch the list.
 */
export function useScrollKeep(list: RefObject<Scrollable | null>, keep?: ScrollKeep) {
  const target = useRef(keep?.current ?? 0);
  const firstRows = useRef(Math.min(FIRST_ROWS_MAX, FIRST_ROWS + Math.ceil(target.current / ROW_MIN))).current;
  const viewport = useRef(0);
  const content = useRef(0);
  const restore = () => {
    if (target.current <= 0 || viewport.current <= 0 || content.current <= 0) return;
    const max = Math.max(0, content.current - viewport.current);
    list.current?.scrollToOffset({ offset: Math.min(target.current, max), animated: false });
    if (max >= target.current) target.current = 0;
  };
  return {
    /** How many rows the list renders at first. */
    firstRows,
    onScroll: (y: number) => {
      if (keep) keep.current = y;
    },
    /** You took over (a drag, a chip, the search box): the list stays where you put it. */
    stop: () => {
      target.current = 0;
    },
    onLayout: (height: number) => {
      viewport.current = height;
      restore();
    },
    onContentSize: (height: number) => {
      content.current = height;
      restore();
    },
  };
}
