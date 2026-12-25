import { useLayoutEffect, useRef } from "react";

/** How long what just came takes no touch, in ms: a double tap's second tap comes within 300 of the first. */
const OPENING_TAP = 400;

/**
 * For what appears under the finger: a sheet, a question in its button's place, a row that moved up. The second tap of
 * a double tap would press something nobody has read, so the view with these props takes no touch for a moment after
 * `shown` changes. A screen reader's press doesn't come this way.
 */
export function useOpeningTap(shown: unknown) {
  const since = useRef(0);
  useLayoutEffect(() => {
    since.current = Date.now();
  }, [shown]);
  return { onStartShouldSetResponderCapture: () => Date.now() - since.current < OPENING_TAP };
}
