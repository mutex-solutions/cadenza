import { useEffect, useState } from "react";

/** Letters half as large again as a browser's own, or a window with room for 30 lines only, as at 200% zoom. */
const isLarge = () => {
  const rem = parseFloat(getComputedStyle(document.documentElement).fontSize) || 16;
  return rem >= 24 || innerHeight / rem < 30;
};

/** Whether a card has to save room above its fields. A keyboard that opens takes height too, but changes nothing here. */
export function useLargeText(): boolean {
  const [large, setLarge] = useState(isLarge);
  useEffect(() => {
    let width = innerWidth;
    const look = () => {
      if (innerWidth === width) return;
      width = innerWidth;
      setLarge(isLarge());
    };
    addEventListener("resize", look);
    return () => removeEventListener("resize", look);
  }, []);
  return large;
}
