import { ApiError } from "@cadenza/app-transport";

/** The wait before asking again by itself: ms, or longer when the server said that it takes no more for a while. */
export function nextTryIn(e: unknown, ms: number): number {
  return Math.max(ms, (e instanceof ApiError ? (e.retryAfter ?? 0) : 0) * 1000);
}
