/**
 * What is under the pointer stays while it is pressed. A list whose new rows come between the press and the release
 * would take the pressed row away, or move another one there: the browser then tells nobody of a click.
 */
import { useLayoutEffect, useRef, useSyncExternalStore } from "react";

let pressed = false;
const draws = new Set<() => void>();

/** rowPress.ts says when a row link is pressed, and when the click is over. */
export function setPressed(now: boolean): void {
  pressed = now;
  if (!now) draws.forEach((draw) => draw());
}

const onRelease = (draw: () => void) => {
  draws.add(draw);
  return () => draws.delete(draw);
};

/** The value as it is now, or, while a row link is pressed, as it was then. */
export function useStill<T>(now: T): T {
  const last = useRef(now);
  const shown = useSyncExternalStore(onRelease, () => (pressed ? last.current : now));
  useLayoutEffect(() => {
    last.current = shown;
  });
  return shown;
}
