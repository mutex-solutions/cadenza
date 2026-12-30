/** The time in seconds, for what a screen says about time left. It goes on while the server is away. */
import { useEffect, useState } from "react";
import { nowSeconds } from "@cadenza/app-state/keys/parts";

export function useNow(): number {
  const [at, setAt] = useState(nowSeconds);
  useEffect(() => {
    const timer = setInterval(() => setAt(nowSeconds()), 1000);
    return () => clearInterval(timer);
  }, []);
  return at;
}
