import { useMemo, useRef } from "react";

/** How much shows above a question you go to. */
const ABOVE = 12;

interface Screen {
  /** jump: at once, for a page that was changed for it. */
  scrollTo: (y: number, jump: boolean) => void;
  /** Where the questions at the top start, and where the page does. */
  topAt: () => number;
  pageAt: () => number;
  /** Another place the screen was about to scroll to is given up. */
  giveUp: () => void;
  jumps: boolean;
}

/**
 * Takes the screen to a question and keeps it there while the page around it is still being laid out: a page just
 * opened is too short to scroll to it, and pictures push it down. A touch ends that, and so does another page.
 */
export function useQuestionScroll(screen: Screen) {
  const now = useRef(screen);
  now.current = screen;
  return useMemo(() => {
    /** The question in the page that is wanted; the page says where it is, again each time that changes. */
    let wanted: string | null = null;
    let at: (() => number) | null = null;
    const go = (to: () => number, jump: boolean) => {
      const s = now.current;
      s.giveUp();
      at = to;
      s.scrollTo(to() - ABOVE, jump);
    };
    return {
      toTop: () => {
        wanted = null;
        go(() => now.current.topAt(), now.current.jumps);
      },
      seek: (id: string) => {
        now.current.giveUp();
        wanted = id;
        at = null;
      },
      onWhere: (id: string, px: number) => {
        if (id === wanted) go(() => now.current.pageAt() + px, now.current.jumps || at !== null);
      },
      /** The page opened or scrolled to something: it says where the question is now if that was for it. */
      onPageMoved: () => {
        at = null;
      },
      /** True when it scrolled. */
      onSize: () => {
        if (!at) return false;
        now.current.scrollTo(at() - ABOVE, true);
        return true;
      },
      stop: () => {
        wanted = null;
        at = null;
      },
    };
  }, []);
}
