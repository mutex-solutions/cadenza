import { useState, type RefObject } from "react";
import { copyText, selectText } from "./clipboard.ts";

/**
 * A Copy button: how its last press ended (null before the first), and how many there were. Words about the end take
 * `presses` as their key, so a screen reader hears them again when the end is the same. When the browser can't copy,
 * what `shown` holds is selected.
 */
export function useCopy(text: string, shown: RefObject<HTMLElement | null>) {
  const [end, setEnd] = useState<{ copied: boolean | null; presses: number }>({ copied: null, presses: 0 });
  const copy = async () => {
    const copied = await copyText(text);
    setEnd(({ presses }) => ({ copied, presses: presses + 1 }));
    if (!copied && shown.current) selectText(shown.current);
  };
  return { ...end, copy };
}
