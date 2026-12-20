/** How long to wait before the next try at reaching a source that is offline. */

const FIRST_MS = 2000;
const MAX_MS = 30_000;

/** The wait before try n (0-based): 2 s, 4 s, 8 s, 16 s, then every 30 s. */
export function retryDelay(attempt: number): number {
  return Math.min(FIRST_MS * 2 ** Math.max(0, attempt), MAX_MS);
}
