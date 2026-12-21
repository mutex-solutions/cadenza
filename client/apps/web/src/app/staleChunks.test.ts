import { describe, expect, it, vi } from "vitest";
import { onPreloadError, settleStaleChunks } from "./staleChunks.ts";

function memory() {
  const m = new Map<string, string>();
  return {
    getItem: (k: string) => m.get(k) ?? null,
    setItem: (k: string, v: string) => void m.set(k, v),
    removeItem: (k: string) => void m.delete(k),
  };
}

describe("stale chunks after a deploy", () => {
  it("reloads once, then lets a second failure through", () => {
    const store = memory();
    const reload = vi.fn();
    const first = new Event("vite:preloadError", { cancelable: true });
    onPreloadError(first, store, reload);
    expect(reload).toHaveBeenCalledTimes(1);
    expect(first.defaultPrevented).toBe(true);
    const second = new Event("vite:preloadError", { cancelable: true });
    onPreloadError(second, store, reload);
    expect(reload).toHaveBeenCalledTimes(1);
    expect(second.defaultPrevented).toBe(false);
  });

  it("can reload again after the app settled", () => {
    const store = memory();
    const reload = vi.fn();
    onPreloadError(new Event("vite:preloadError", { cancelable: true }), store, reload);
    settleStaleChunks(store);
    onPreloadError(new Event("vite:preloadError", { cancelable: true }), store, reload);
    expect(reload).toHaveBeenCalledTimes(2);
  });

  it("never loops when storage is blocked", () => {
    const reload = vi.fn();
    const blocked = {
      getItem: () => {
        throw new Error("blocked");
      },
      setItem: () => undefined,
    };
    onPreloadError(new Event("vite:preloadError", { cancelable: true }), blocked, reload);
    expect(reload).not.toHaveBeenCalled();
  });
});
