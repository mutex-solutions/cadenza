import { useEffect, useRef, useState, type RefObject } from "react";
import { followQuestions, readingLine, type Asked, type SeenCard } from "@cadenza/app-state";

interface Screen {
  /** Where the questions at the top start, and where the page does. */
  topAt: RefObject<number>;
  pageAt: RefObject<number>;
  /** The screen is on its way to a question, or keeps it in place: nothing on the way there is named. */
  going: () => boolean;
}

/**
 * The question the bar names: the one on screen while you scroll, or the one you went to. The page says where its
 * questions are, and the screen how far it is scrolled. `was` is the one you were at when you left the screen.
 */
export function useInView(asked: readonly Asked[], topId: string | undefined, screen: Screen, was: string | undefined) {
  const [follow] = useState(() => followQuestions(was));
  // Named by scrolling: with how many questions open then, as an answer is news again.
  const [{ id: named, scrolledWith }, setNamed] = useState<{ id?: string; scrolledWith?: number }>({});
  const open = asked.filter((a) => a.state === "open").length;
  const at = useRef({ y: 0, height: 0, content: 0, topHeight: 0, inPage: [] as SeenCard[] });
  const look = () => {
    const { y, height, content, topHeight, inPage } = at.current;
    if (!height || screen.going()) return;
    const top = screen.topAt.current;
    const cards = [
      ...(topId ? [{ id: topId, top, bottom: top + topHeight }] : []),
      ...inPage.map((c) => ({ id: c.id, top: c.top + screen.pageAt.current, bottom: c.bottom + screen.pageAt.current })),
    ];
    // One taken back has no number, so the bar can't name it.
    const counted = cards.filter((c) => asked.some((a) => a.q.id === c.id && a.state !== "withdrawn"));
    const seen = counted.map((c) => ({ id: c.id, top: c.top - y, bottom: c.bottom - y }));
    const id = follow.look(seen, { height, line: readingLine({ height, scrolled: y, page: content }) });
    setNamed((was) => (was.id === id ? was : { id, scrolledWith: open }));
  };
  const latest = useRef(look);
  latest.current = look;
  useEffect(() => latest.current(), [asked, topId]);
  return {
    named: asked.some((a) => a.q.id === named) ? named : undefined,
    /** The name changed only because you scrolled. */
    quiet: scrolledWith === open,
    goTo: (id: string) => {
      follow.goTo(id);
      setNamed({ id });
    },
    onTouch: follow.touched,
    onScroll: (y: number) => {
      at.current.y = y;
      look();
    },
    onLayout: (height: number) => {
      at.current.height = height;
      look();
    },
    onSize: (content: number) => {
      at.current.content = content;
    },
    onTopHeight: (topHeight: number) => {
      at.current.topHeight = topHeight;
      look();
    },
    /** Where the questions in the page are, from its top. */
    onPlaces: (inPage: SeenCard[]) => {
      at.current.inPage = inPage;
      look();
    },
  };
}
