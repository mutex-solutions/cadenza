import type { Limiter } from "./relay.ts";

/** A fixed-window in-memory limiter for the local runner and tests; Cloudflare's binding replaces it. */
export function memoryLimiter(max: number, periodMs: number, now: () => number): Limiter {
  const windows = new Map<string, { start: number; count: number }>();
  return {
    limit({ key }) {
      const t = now();
      let w = windows.get(key);
      if (!w || t - w.start >= periodMs) {
        w = { start: t, count: 0 };
        windows.set(key, w);
      }
      w.count++;
      return Promise.resolve({ success: w.count <= max });
    },
  };
}
