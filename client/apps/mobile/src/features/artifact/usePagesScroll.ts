import { useCallback, useRef, type RefObject } from "react";
import type { ScrollViewInstance } from "react-native";
import { jsCall } from "../../lib/bridge";

/** The screen's scroll view, and what else hears its scrolling. */
export interface Under {
  scroll: RefObject<ScrollViewInstance | null>;
  onScroll?: (offset: number) => void;
  onContentSizeChange?: () => void;
}

/** The screen's scroll view under a paged post: it tells the viewer where the screen's top is, and scrolls for it. */
export function usePagesScroll(under: Under, paged: boolean, inject: RefObject<((js: string) => void) | null>) {
  const { scroll } = under;
  const y = useRef(0);
  const top = useRef(0);
  // A jump further than the page was tall lands once the page has grown.
  const pending = useRef<number | null>(null);
  const scrollTo = (to: number) => scroll.current?.scrollTo({ y: to, animated: false });
  // The viewer starts out thinking its top is the screen's: it hears where the screen is before the first scroll too.
  const tellTop = useCallback(() => {
    if (paged) inject.current?.(jsCall("scrolled", Math.round(y.current - top.current)));
  }, [paged, inject]);
  return {
    /** The post was drawn again: no jump is waiting any more. */
    restart: useCallback(() => {
      pending.current = null;
      tellTop();
    }, [tellTop]),
    /** The screen goes somewhere else: no jump is waiting any more. */
    giveUp: () => {
      pending.current = null;
    },
    onTop: (offset: number) => {
      top.current = offset;
      tellTop();
    },
    onScrollBy: (px: number) => {
      const to = Math.max(0, y.current + px);
      pending.current = to;
      scrollTo(to);
    },
    onScroll: (offset: number) => {
      under.onScroll?.(offset);
      y.current = offset;
      if (pending.current !== null && Math.abs(pending.current - offset) < 1) pending.current = null;
      tellTop();
    },
    onContentSizeChange: () => {
      under.onContentSizeChange?.();
      if (pending.current === null) return;
      scrollTo(pending.current);
      pending.current = null;
    },
  };
}
