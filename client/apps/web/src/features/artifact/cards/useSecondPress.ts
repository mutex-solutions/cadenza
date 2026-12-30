/** Stops a second press on what comes up after a card is answered: the next request moves to where the first one was. */
import { useLayoutEffect, useRef, type MouseEvent } from "react";
import { settle } from "../../sharing/useSettled.ts";

/**
 * Give what it returns to onClickCapture of the box around the cards. For a moment after one of `cards` is gone, a click
 * or a key on Allow, Approve or their No does nothing. `artifact` is whose cards they are: another one's are new.
 */
export function useSecondPress(artifact: string, cards: readonly string[]) {
  const shown = useRef({ artifact, cards });
  const gone = useRef(-Infinity);
  useLayoutEffect(() => {
    const before = shown.current;
    shown.current = { artifact, cards };
    if (before.artifact !== artifact) gone.current = -Infinity;
    else if (before.cards.some((id) => !cards.includes(id))) gone.current = performance.now();
  });
  return (e: MouseEvent<HTMLElement>) => {
    const row = e.target instanceof Element ? e.target.closest(".cz-send.two") : null;
    // Only where a key answers a request, and not in a dialog that a card opened: that stands elsewhere on the page.
    const answers = !!row?.querySelector("[aria-keyshortcuts]") && e.currentTarget.contains(row);
    if (answers && performance.now() - gone.current < settle.ms) e.stopPropagation();
  };
}
