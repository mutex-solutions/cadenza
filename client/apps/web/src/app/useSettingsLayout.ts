// The Settings and Admin rails scale with the app's text, which media queries don't measure.
import { useCallback, useState } from "react";
import { useNarrow } from "./useNarrow.ts";

export function useSettingsLayout() {
  const phone = useNarrow();
  const [tight, setTight] = useState(false);
  const page = useCallback((node: HTMLDivElement | null) => {
    if (!node || typeof ResizeObserver === "undefined") return;
    const measure = () => {
      const rem = parseFloat(getComputedStyle(document.documentElement).fontSize);
      setTight(node.clientWidth > 0 && node.clientWidth <= 40 * rem);
    };
    measure();
    const observer = new ResizeObserver(measure);
    observer.observe(node);
    return () => observer.disconnect();
  }, []);
  return { page, narrow: phone || tight };
}
