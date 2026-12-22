import { useLayoutEffect, useRef, useState } from "react";
import { BackHandler, type ScrollViewInstance } from "react-native";

/**
 * Whether a web page fills the screen, for the screen that hides everything else meanwhile. Android's Back leaves it
 * before it leaves the artifact, and the artifact scrolls back to where it was.
 * `report` hears each change, and false when the artifact closes; it must keep its identity.
 */
export function useFullScreen(report?: (on: boolean) => void) {
  const [on, setOn] = useState(false);
  const scroll = useRef<ScrollViewInstance>(null);
  const y = useRef(0);
  const leaving = useRef(false);

  // A layout effect: it must run before the ScrollView reports its new content size.
  useLayoutEffect(() => {
    if (!on) return;
    report?.(true);
    const back = BackHandler.addEventListener("hardwareBackPress", () => {
      setOn(false);
      return true;
    });
    return () => {
      leaving.current = true;
      back.remove();
      report?.(false);
    };
  }, [on, report]);

  return {
    on,
    set: setOn,
    scroll,
    /** Remembers the place, but not the jump to the top that hiding the rest causes. */
    onScroll: (offset: number) => {
      if (!on && !leaving.current) y.current = offset;
    },
    /** The rest was hidden or is back: show the page's top, or the place the reader left. */
    onContentSizeChange: () => {
      if (!on && !leaving.current) return;
      leaving.current = false;
      scroll.current?.scrollTo({ y: on ? 0 : y.current, animated: false });
    },
  };
}
