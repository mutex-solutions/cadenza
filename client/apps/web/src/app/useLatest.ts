import { useCallback, useRef } from "react";

/**
 * Guards a loader against out-of-order replies: each call to begin() returns
 * a check that stays true only until the next begin(), so a slow earlier
 * reply never overwrites a newer one (e.g. a refresh after a role change).
 */
export function useLatest(): () => () => boolean {
  const gen = useRef(0);
  return useCallback(() => {
    const mine = ++gen.current;
    return () => gen.current === mine;
  }, []);
}
