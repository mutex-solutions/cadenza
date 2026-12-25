/** Holds an answer back until its card has been in place for a moment, so a second tap never answers what just appeared under it. */
import { useEffect, useState } from "react";

/**
 * How long a card is shown before it can be allowed.
 * @internal Exported for its tests, which shorten it.
 */
export const settle = { ms: 1000 };

/** Whether what `key` names has been shown long enough to answer it. False again as soon as `key` changes. */
export function useSettled(key: string): boolean {
  const [seen, setSeen] = useState<string>();
  useEffect(() => {
    const timer = setTimeout(() => setSeen(key), settle.ms);
    return () => clearTimeout(timer);
  }, [key]);
  return seen === key;
}
