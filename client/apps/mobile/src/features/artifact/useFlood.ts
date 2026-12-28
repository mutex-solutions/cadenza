import { useRef, useState } from "react";

/** More messages than this in one second, none from our own script: a page keeps the app busy. */
const MOST = 1000;
const SPAN = 1000;

/**
 * An artifact's web page can write to the app too. Each message is dropped, but a flood of them takes all of the app's
 * time. `strange` counts one that isn't ours; after too many `flooded` is true, until `again` opens a new page, and `stopped` is called.
 */
export function useFlood(stopped: () => void) {
  const [flooded, setFlooded] = useState(false);
  const seen = useRef({ since: 0, count: 0 });
  return {
    flooded,
    strange() {
      const now = Date.now();
      if (now - seen.current.since >= SPAN) seen.current = { since: now, count: 0 };
      if (++seen.current.count !== MOST + 1) return;
      setFlooded(true);
      stopped();
    },
    again(open: () => void) {
      seen.current = { since: 0, count: 0 };
      setFlooded(false);
      open();
    },
  };
}
