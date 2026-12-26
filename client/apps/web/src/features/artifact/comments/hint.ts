import { useEffect, useRef, useState } from "react";
import { makePref } from "../../../app/prefs.ts";

/**
 * The first comment button once said "Comment" in this browser.
 * @internal Exported for its tests.
 */
export const hintSeenPref = makePref<boolean>("cadenza.comment-hint.seen", false, (raw) => raw === "1" || raw === "0");

/**
 * Whether the first comment button says "Comment": on the first artifact somebody can comment on, while it stays open
 * and until a button is pressed (over).
 */
export function useCommentHint(artifactId: string, able: boolean): { show: () => boolean; over: () => void } {
  const [first] = useState(() => (hintSeenPref.get() ? "" : artifactId));
  const pressed = useRef(false);
  useEffect(() => {
    if (able) hintSeenPref.set(true);
  }, [able]);
  return {
    show: () => first === artifactId && !pressed.current,
    over: () => {
      pressed.current = true;
    },
  };
}
