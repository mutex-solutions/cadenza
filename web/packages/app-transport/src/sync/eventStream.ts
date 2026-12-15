/** Wiring a server-sent event stream of changes to the sync engine's handlers. */
import type { Event as ChangeEvent } from "../api.gen.ts";
import type { EventSourceLike } from "./types.ts";

export interface StreamHandlers {
  /** Any sign of life from the stream. */
  alive: () => void;
  /** The stream (re)opened: what was missed must be reloaded. */
  opened: () => void;
  change: (e: ChangeEvent) => void;
  /** The server can't replay what was missed. */
  reset: () => void;
  /** The stream failed; `closedForGood` when it will not retry by itself. */
  error: (closedForGood: boolean) => void;
}

/** Attaches the handlers to an open EventSource. Malformed change messages are skipped. */
export function listenToStream(es: EventSourceLike, h: StreamHandlers): void {
  for (const type of ["open", "ready"]) {
    es.addEventListener(type, () => {
      h.alive();
      h.opened();
    });
  }
  es.addEventListener("change", (m) => {
    h.alive();
    let e: ChangeEvent;
    try {
      e = JSON.parse(m.data) as ChangeEvent;
    } catch {
      return;
    }
    h.change(e);
  });
  es.addEventListener("reset", () => h.reset());
  es.onerror = () => h.error(es.readyState === 2);
}
