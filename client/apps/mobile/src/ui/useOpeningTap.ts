import { useLayoutEffect, useRef } from "react";
import { OPENING_TAP } from "../lib/openingTap";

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
