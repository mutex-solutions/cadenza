// The library comes back where you left it: the screen around it keeps the offset while an artifact is open.
import { useRef, type RefObject } from "react";

/** Where the library list was scrolled to, held by the screen that outlives it. */
export interface ScrollKeep {
  current: number;
}

interface Scrollable {
  scrollToOffset: (p: { offset: number; animated?: boolean }) => void;
}

/**
 * Remembers the offset as you scroll and scrolls back to it once the rows are laid out. Rows render in batches, so it
 * moves as far as the content allows each time it grows, until it reaches the kept place or you scroll yourself.
 */
export function useScrollKeep(list: RefObject<Scrollable | null>, keep?: ScrollKeep) {
  const target = useRef(keep?.current ?? 0);
  const viewport = useRef(0);
  const content = useRef(0);
  const restore = (height: number) => {
    if (target.current <= 0 || viewport.current <= 0 || height <= 0) return;
    const max = Math.max(0, height - viewport.current);
    list.current?.scrollToOffset({ offset: Math.min(target.current, max), animated: false });
    if (max >= target.current) target.current = 0;
  };
  return {
    onScroll: (y: number) => {
      if (keep) keep.current = y;
    },
    onDrag: () => {
      target.current = 0;
    },
    onLayout: (height: number) => {
      viewport.current = height;
      restore(content.current);
    },
    onContentSize: (height: number) => {
      content.current = height;
      restore(height);
    },
  };
}
