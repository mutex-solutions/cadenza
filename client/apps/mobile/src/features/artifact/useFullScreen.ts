import { useLayoutEffect, useRef, useState } from "react";
import { BackHandler, type ScrollViewInstance } from "react-native";

/**
 * Whether a web page fills the screen. Android's Back leaves it before the artifact, which scrolls back to where it was.
 * `report` hears each change and must keep its identity.
 */
export function useFullScreen(report?: (on: boolean) => void) {
  const [on, setOn] = useState(false);
  const scroll = useRef<ScrollViewInstance>(null);
  const y = useRef(0);
  const leaving = useRef(false);

  // Must run before the ScrollView reports its new content size.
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
    scrollTo: (to: number, jump = false) => scroll.current?.scrollTo({ y: Math.max(0, to), animated: !jump }),
    onScroll: (offset: number) => {
      if (!on && !leaving.current) y.current = offset;
    },
    onContentSizeChange: () => {
      if (!on && !leaving.current) return;
      leaving.current = false;
      scroll.current?.scrollTo({ y: on ? 0 : y.current, animated: false });
    },
  };
}
