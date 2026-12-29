// Changes the server didn't begin, because the account made too many this minute, go again when it takes them.
import { ApiError } from "./apiError.ts";

/** How often one change goes again: with a wait of up to a minute each time, longer than any burst of changes. */
const TRIES = 5;

const mustWait = (e: unknown): e is ApiError => e instanceof ApiError && e.rateLimited && e.reason === "wait";

function pause(ms: number, signal?: AbortSignal): Promise<void> {
  return new Promise((resolve, reject) => {
    const stop = () => {
      clearTimeout(timer);
      reject(new DOMException("Stopped", "AbortError"));
    };
    const timer = setTimeout(() => {
      signal?.removeEventListener("abort", stop);
      resolve();
    }, ms);
    if (signal?.aborted) stop();
    else signal?.addEventListener("abort", stop, { once: true });
  });
}

/**
 * Sends changes in turn: one that has to wait goes again by itself, and later ones of the same thing (an artifact and its
 * undo) go after it. may throws when nothing should be sent any more, asked after each wait.
 */
export function inTurns() {
  const last = new Map<string, Promise<unknown>>();

  return async function send<T>(thing: string, once: () => Promise<T>, may: () => void, signal?: AbortSignal): Promise<T> {
    let refused: ApiError | undefined;
    if (!last.has(thing)) {
      try {
        return await once();
      } catch (e) {
        if (!mustWait(e)) throw e;
        refused = e;
      }
    }
    const again = async () => {
      for (let n = 1; ; n++) {
        if (refused) await pause((refused.retryAfter ?? 1) * 1000, signal);
        may();
        try {
          return await once();
        } catch (e) {
          if (!mustWait(e) || n === TRIES) throw e;
          refused = e;
        }
      }
    };
    const mine = (last.get(thing) ?? Promise.resolve()).then(again);
    const over = mine
      .catch(() => undefined)
      .then(() => {
        if (last.get(thing) === over) last.delete(thing);
      });
    last.set(thing, over);
    return mine;
  };
}
