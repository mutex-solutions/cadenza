import { useCallback, useEffect, useState } from "react";
import type { SentCopy } from "@cadenza/app-transport/api";

const DAY = 86_400_000;

/** Draws again the moment one of these pages ends, so nothing calls it public any more. Returns the same, for a press that finds one ended. */
export function useNextEnd(copies: readonly SentCopy[]): () => void {
  const [drawn, setDrawn] = useState(0);
  const draw = useCallback(() => setDrawn((n) => n + 1), []);
  const next = Math.min(...copies.map((c) => c.ends_at || Infinity).filter((at) => at > Date.now()));
  useEffect(() => {
    if (next === Infinity) return;
    // A day at most: a timer can't wait for months.
    const timer = setTimeout(draw, Math.min(next - Date.now() + 1, DAY));
    return () => clearTimeout(timer);
  }, [next, drawn, draw]);
  return draw;
}
