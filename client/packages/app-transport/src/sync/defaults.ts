/** Timing defaults shared by the live stream and polling. */
import type { SyncOptions } from "./types.ts";

export { EMPTY } from "./emptyState.ts";

export const MAX_SSE_ERRORS = 3;
/** A live stream that has not opened after this long never will: its connection may have gone without a word. */
export const STREAM_OPEN_MS = 10_000;
export const MAX_BACKOFF_MS = 60_000;
/** How often an engine at rest asks for changes. */
export const REST_POLL_MS = 60_000;

/** How long to wait after a failed poll: what the server asked at least, and not every device at the same moment. */
export const waitAfter = (backoff: number, floor: number): number =>
  Math.max(backoff, floor) + 1 + Math.floor(Math.random() * backoff * 0.2);

export function syncOptions(opts: SyncOptions) {
  // An option passed as undefined keeps its default: setTimeout(poll, undefined) would poll without pause.
  return {
    ...opts,
    libraryOnly: opts.libraryOnly ?? false,
    pollMs: opts.pollMs ?? 5000,
    debounceMs: opts.debounceMs ?? 150,
    maxCachedThreads: opts.maxCachedThreads ?? 30,
  };
}
