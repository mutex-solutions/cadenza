import { useLayoutEffect, useRef, type RefObject } from "react";

/** A row, or a folded line that stands for its rows. */
const ROWS = ".lrow, .fold, .older-h, .sess-fold";

/**
 * What goes from below the rows, Load more or the line about a server that is away, leaves its room empty. Where that
 * room fills the window the library would look empty: then the list goes back just enough to show its last row. While a
 * row is in sight the list stays where it is.
 */
export function useEndInView(list: RefObject<HTMLElement | null>, more: boolean, away: boolean): void {
  const was = useRef({ more, away });
  useLayoutEffect(() => {
    const gone = (was.current.more && !more) || (was.current.away && !away);
    was.current = { more, away };
    const el = list.current;
    // A source that another follows: the next one's band is in sight.
    if (!gone || !el || el.closest(".src-sec")?.nextElementSibling) return;
    const row = [...el.querySelectorAll(ROWS)].at(-1);
    if (!row) return;
    const side = el.closest(".side-list");
    const top = side ? side.getBoundingClientRect().top : (document.querySelector(".lib-top")?.getBoundingClientRect().bottom ?? 0);
    // The end of a row is its padding, without words.
    const padding = parseFloat(getComputedStyle(document.documentElement).fontSize) || 16;
    if (row.getBoundingClientRect().bottom - padding <= top) row.scrollIntoView?.({ block: "nearest", behavior: "instant" });
  }, [list, more, away]);
}
