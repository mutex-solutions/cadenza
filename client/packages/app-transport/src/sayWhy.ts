// Errors made of others, in words for the person who reads them.
import { ApiError, KEPT, PlainError } from "./apiError.ts";

/** Does work of the phone or the browser; when that fails, the error says so in these words and keeps theirs as its cause. */
export async function orSay<T>(words: string, work: () => T | Promise<T>): Promise<T> {
  try {
    return await work();
  } catch (e) {
    throw e instanceof PlainError ? e : new PlainError(words, { cause: e });
  }
}

/** Why words didn't go when their files couldn't: whatever became of the files, the words never left. */
export function heldBack(e: unknown): unknown {
  if (!(e instanceof ApiError) || !e.offline) return e;
  return new ApiError(e.kind, e.message, 0, e.neverSent ? KEPT : `Nothing was sent. ${KEPT}`, undefined, { neverSent: true });
}
