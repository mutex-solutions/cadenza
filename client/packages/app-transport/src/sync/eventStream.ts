/** Wiring a server-sent event stream of changes to the sync engine's handlers. */
import type { Event as ChangeEvent } from "../api.gen.ts";
import { STREAM_OPEN_MS } from "./defaults.ts";
import type { EventSourceLike } from "./types.ts";

const CLOSED = 2; // EventSource.CLOSED

export interface StreamHandlers {
  /** Any sign of life from the stream. */
  alive: () => void;
  /** The stream (re)opened: what was missed must be reloaded. */
  opened: () => void;
  change: (e: ChangeEvent) => void;
  /** The server can't replay what was missed. */
  reset: () => void;
  /** The stream failed; `closedForGood` when it will not retry by itself, or got no answer in time. */
  error: (closedForGood: boolean) => void;
}

/** Attaches the handlers to an open EventSource, for as long as it is the current one. Malformed change messages are skipped. */
export function listenToStream(es: EventSourceLike, current: () => boolean, handlers: StreamHandlers): void {
  const h: StreamHandlers = {
    alive: () => current() && handlers.alive(),
    opened: () => current() && handlers.opened(),
    change: (e) => current() && handlers.change(e),
    reset: () => current() && handlers.reset(),
    error: (closedForGood) => current() && handlers.error(closedForGood),
  };
  // A connection that went away without a word neither opens nor fails, and an EventSource waits for it forever.
  let opening: ReturnType<typeof setTimeout>;
  const waitForOpen = () => {
    clearTimeout(opening);
    opening = setTimeout(() => {
      if (es.readyState !== CLOSED) h.error(true);
    }, STREAM_OPEN_MS);
  };
  const alive = () => {
    clearTimeout(opening);
    h.alive();
  };
  waitForOpen();
  for (const type of ["open", "ready"]) {
    es.addEventListener(type, () => {
      alive();
      h.opened();
    });
  }
  es.addEventListener("change", (m) => {
    alive();
    let e: ChangeEvent;
    try {
      e = JSON.parse(m.data) as ChangeEvent;
    } catch {
      return;
    }
    h.change(e);
  });
  es.addEventListener("reset", () => h.reset());
  es.onerror = () => {
    waitForOpen();
    h.error(es.readyState === CLOSED);
  };
}
