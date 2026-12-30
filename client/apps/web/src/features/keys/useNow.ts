/** The time in seconds, for what a screen says about time left. It goes on while the server is away. */
import { useEffect, useState } from "react";

const now = () => Math.floor(Date.now() / 1000);

export function useNow(): number {
  const [at, setAt] = useState(now);
  useEffect(() => {
    const timer = setInterval(() => setAt(now()), 1000);
    return () => clearInterval(timer);
  }, []);
  return at;
}
