import { useRef } from "react";
import type { ReadingPlace } from "../../lib/readingPlace";

/** Keeps how far the screen is scrolled, and brings it back there once enough of it is drawn, unless you scrolled yourself. */
export function useScrollBack(place: ReadingPlace, scrollTo: (y: number) => void) {
  const [wanted, height] = [useRef(place.y ?? 0), useRef(0)];
  return {
    onLayout: (h: number) => {
      height.current = h;
    },
    onScroll: (y: number) => {
      if (!wanted.current) place.y = y;
    },
    onDrag: () => {
      wanted.current = 0;
    },
    onSize: (h: number) => {
      if (!wanted.current || h < wanted.current + height.current) return;
      scrollTo(wanted.current);
      wanted.current = 0;
    },
  };
}
