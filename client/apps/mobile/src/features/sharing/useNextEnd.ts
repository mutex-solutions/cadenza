import { serverNow } from "@cadenza/app-transport";
import { useCallback, useEffect, useState } from "react";

const DAY = 86_400_000;

/** Draws again the moment one of these pages or links ends, so nothing calls it open any more. Returns the same, for a press that finds one ended. */
export function useNextEnd(ending: readonly { ends_at?: number }[]): () => void {
  const [drawn, setDrawn] = useState(0);
  const draw = useCallback(() => setDrawn((n) => n + 1), []);
  const next = Math.min(...ending.map((c) => c.ends_at || Infinity).filter((at) => at > serverNow()));
  useEffect(() => {
    if (next === Infinity) return;
    // A day at most: a timer can't wait for months.
    const timer = setTimeout(draw, Math.min(next - serverNow() + 1, DAY));
    return () => clearTimeout(timer);
  }, [next, drawn, draw]);
  return draw;
}
