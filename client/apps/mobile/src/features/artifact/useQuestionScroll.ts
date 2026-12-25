import { useMemo, useRef } from "react";

/** How much shows above a question you go to. */
const ABOVE = 12;

interface Screen {
  /** jump: at once, for a page that was changed for it. */
  scrollTo: (y: number, jump: boolean) => void;
  /** Where the questions at the top start, and where the page does. */
  topAt: { current: number };
  pageAt: { current: number };
  /** Each gives up another place the screen was about to scroll to. */
  giveUp: (() => void)[];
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
    const giveUp = () => now.current.giveUp.forEach((f) => f());
    const go = (to: () => number, jump: boolean) => {
      giveUp();
      at = to;
      now.current.scrollTo(to() - ABOVE, jump);
    };
    return {
      toTop: () => {
        wanted = null;
        go(() => now.current.topAt.current, now.current.jumps);
      },
      seek: (id: string) => {
        giveUp();
        wanted = id;
        at = null;
      },
      onWhere: (id: string, px: number) => {
        if (id === wanted) go(() => now.current.pageAt.current + px, now.current.jumps || at !== null);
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
      /** On the way to a question, or keeping it in place. */
      going: () => wanted !== null || at !== null,
      stop: () => {
        wanted = null;
        at = null;
      },
    };
  }, []);
}

/**
 * The screen's own handlers, each telling the way to a question first: a touch, a drag, a drawing and the whole
 * window end it, and after the page moved it says again where the question is.
 */
type PageHandlers = { onPage: (m: never) => void; onScrollBy: (px: number) => void; onDraw: () => void };

export function aroundQuestionScroll<V extends PageHandlers>(
  q: ReturnType<typeof useQuestionScroll>,
  o: { viewer: V; onDrag: () => void; onFull: (on: boolean) => void },
) {
  return {
    list: {
      onTouchStart: q.stop,
      onScrollBeginDrag: () => {
        q.stop();
        o.onDrag();
      },
    },
    viewer: {
      ...o.viewer,
      onWhere: q.onWhere,
      onPage: (m: Parameters<V["onPage"]>[0]) => {
        q.onPageMoved();
        o.viewer.onPage(m);
      },
      onScrollBy: (px: number) => {
        q.onPageMoved();
        o.viewer.onScrollBy(px);
      },
      onDraw: () => {
        q.stop();
        o.viewer.onDraw();
      },
      onFull: (on: boolean) => {
        if (on) q.stop();
        o.onFull(on);
      },
    },
  };
}
