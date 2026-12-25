// Browsers open only six connections to a server over HTTP/1.1, and every tab's live stream holds one: the seventh tab
// would not load. On plain http a hidden tab lets go of its stream. HTTP/2, which needs https, has no such limit.
import type { SyncEngine } from "@cadenza/app-transport";

/** Switching between tabs for a moment changes nothing. */
const REST_AFTER_MS = 5_000;

/** Rests the sync engine while the tab is hidden. Returns how to stop. */
export function restWhenHidden(sync: Pick<SyncEngine, "rest" | "wake">, protocol = location.protocol): () => void {
  if (protocol !== "http:") return () => undefined;
  let timer: ReturnType<typeof setTimeout> | undefined;
  const look = () => {
    clearTimeout(timer);
    if (document.visibilityState === "hidden") timer = setTimeout(() => sync.rest(), REST_AFTER_MS);
    else sync.wake();
  };
  document.addEventListener("visibilitychange", look);
  look();
  return () => {
    clearTimeout(timer);
    document.removeEventListener("visibilitychange", look);
  };
}
