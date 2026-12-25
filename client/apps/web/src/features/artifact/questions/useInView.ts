import { useCallback, useEffect, useState } from "react";
import { followQuestions, readingLine, type Asked } from "@cadenza/app-state";
import { barBottom } from "../post/pagesHost.ts";

/** What moves the page by hand, or can. */
const TOUCHES = ["wheel", "touchstart", "pointerdown", "keydown"];

/** The question the bar names: the one on screen while you scroll, or the one you went to, or `was` when you come back. */
export function useInView(asked: readonly Asked[], was: string | undefined) {
  const [follow] = useState(() => followQuestions(was));
  const [named, setNamed] = useState<string>();

  useEffect(() => {
    // One taken back has no number, so the bar can't name it.
    const counted = new Set(asked.filter((a) => a.state !== "withdrawn").map((a) => a.q.id));
    if (!counted.size) return;
    const look = () => {
      const head = barBottom();
      const cards = [...document.querySelectorAll<HTMLElement>("[data-question]")].flatMap((el) => {
        const id = el.dataset.question ?? "";
        const { left, right, top, bottom } = el.getBoundingClientRect();
        // On a narrow window files lie side by side: the others are beside the screen.
        const middle = (left + right) / 2;
        return counted.has(id) && middle > 0 && middle < window.innerWidth ? [{ id, top: top - head, bottom: bottom - head }] : [];
      });
      const line = readingLine({ height: window.innerHeight, scrolled: window.scrollY, page: document.documentElement.scrollHeight });
      setNamed(follow.look(cards, { height: window.innerHeight - head, line: line - head }));
    };
    let frame = 0;
    const soon = () => {
      cancelAnimationFrame(frame);
      frame = requestAnimationFrame(look);
    };
    soon();
    // Turning a page or opening a part changes the height, not always the place scrolled to.
    const sizes = typeof ResizeObserver === "function" ? new ResizeObserver(soon) : undefined;
    sizes?.observe(document.body);
    // Also the row of files that scrolls sideways.
    window.addEventListener("scroll", soon, { passive: true, capture: true });
    window.addEventListener("resize", soon);
    return () => {
      cancelAnimationFrame(frame);
      sizes?.disconnect();
      window.removeEventListener("scroll", soon, { capture: true });
      window.removeEventListener("resize", soon);
    };
  }, [asked, follow]);

  useEffect(() => {
    for (const t of TOUCHES) window.addEventListener(t, follow.touched, { passive: true, capture: true });
    return () => {
      for (const t of TOUCHES) window.removeEventListener(t, follow.touched, { capture: true });
    };
  }, [follow]);

  const goTo = useCallback(
    (id: string) => {
      follow.goTo(id);
      setNamed(id);
    },
    [follow],
  );
  return { named: asked.some((a) => a.q.id === named) ? named : undefined, goTo };
}
