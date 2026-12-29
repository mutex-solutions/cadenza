// A limit on how long one request may take. The phone's network code has none of its own, so a request made while
// the connection goes or comes back could stay open for good, and what waits for it with it.
import { unreachable } from "./apiError.ts";

/** For moving a file, and for the calls the server answers only after asking another server or moving files. */
export const FILE_LIMIT_MS = 10 * 60_000;

/**
 * Runs work, which should stop when its signal does, and fails after ms, also when work never stops: as unreachable,
 * or with what `late` makes. `outer` is the caller's own signal: it stops the work as before. Work that moves on calls
 * `again` and has that long from then.
 */
export async function withTimeLimit<T>(
  ms: number,
  work: (signal: AbortSignal, again: (ms: number) => void) => Promise<T>,
  outer?: AbortSignal,
  late: () => Error = unreachable,
): Promise<T> {
  const ctl = new AbortController();
  const stop = () => ctl.abort();
  if (outer?.aborted) stop();
  outer?.addEventListener("abort", stop);
  let timer: ReturnType<typeof setTimeout> | undefined;
  let ended = false;
  let end = () => {};
  const again = (within: number) => {
    clearTimeout(timer);
    if (!ended) timer = setTimeout(end, within);
  };
  const over = new Promise<never>((_, reject) => {
    end = () => {
      reject(late());
      stop();
    };
  });
  again(ms);
  try {
    return await Promise.race([work(ctl.signal, again), over]);
  } finally {
    ended = true;
    clearTimeout(timer);
    outer?.removeEventListener("abort", stop);
  }
}
