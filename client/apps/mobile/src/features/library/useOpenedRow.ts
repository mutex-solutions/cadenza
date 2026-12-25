// Back from an artifact puts a screen reader on the row it was opened from: the library is drawn anew then, and the
// phone would start at its top.
import { useEffect, useMemo, useRef, useState, type ComponentRef } from "react";
import { AccessibilityInfo, type View } from "react-native";
import type { ScrollKeep } from "./useScrollKeep";

// TalkBack can choose a first focus of its own after the rows are drawn: it takes up to 550 ms after a sheet.
const AGAIN_MS = 700;

/** Rows are named by a key that stays the same while the library is away. */
export function useOpenedRow(keep?: ScrollKeep) {
  const [back] = useState(() => keep?.opened);
  const waits = useRef(back !== undefined);
  const over = useRef(false);
  const again = useRef<ReturnType<typeof setTimeout>>(undefined);
  const row = useRef<ComponentRef<typeof View>>(null);
  useEffect(() => {
    if (keep) keep.opened = undefined;
  }, [keep]);
  useEffect(() => () => clearTimeout(again.current), []);
  return useMemo(
    () => ({
      /** The ref for the row that was opened; none for the others. */
      refOf: (key: string) => (key === back ? row : undefined),
      opened: (key: string) => {
        if (keep) keep.opened = key;
      },
      /** The list has drawn rows: goes to the row, and once more in case the screen reader went elsewhere by itself. */
      onDrawn: () => {
        if (!waits.current || !row.current) return;
        waits.current = false;
        const go = () =>
          void AccessibilityInfo.isScreenReaderEnabled().then(
            (on) => on && !over.current && row.current && AccessibilityInfo.sendAccessibilityEvent(row.current, "focus"),
            () => undefined,
          );
        go();
        again.current = setTimeout(go, AGAIN_MS);
      },
      /** You took over: the focus stays where you put it. */
      stop: () => {
        waits.current = false;
        over.current = true;
      },
    }),
    [back, keep],
  );
}
