/** ThreadRefresh applies views and drops confirmed 404s under the engine's rules. */
import { describe, expect, it, vi } from "vitest";
import { ApiError } from "../client.ts";
import type { SyncState } from "./types.ts";
import { ThreadRefresh, isStopError, withoutUnavailable } from "./threadRefresh.ts";

describe("thread refresh helpers", () => {
  it("clears unavailable entries only for listed threads", () => {
    const unavailable = {
      a: new ApiError("not_found", "gone", 404),
      b: new ApiError("offline", "offline", 0),
    };
    expect(withoutUnavailable(unavailable, ["c"])).toBe(unavailable);
    expect(withoutUnavailable(unavailable, ["a"])).toEqual({ b: unavailable.b });
  });

  it("stops retrying unauthorized, forbidden and 403 errors", () => {
    expect(isStopError(new ApiError("unauthorized", "no", 401))).toBe(true);
    expect(isStopError(new ApiError("forbidden", "no", 403))).toBe(true);
    expect(isStopError(new ApiError("offline", "no", 0))).toBe(false);
  });

  it("evicts a thread on a 404 and records it unavailable", async () => {
    const state: SyncState = {
      ready: true,
      fromCache: false,
      inbox: [],
      threads: { t1: { thread: { id: "t1" } } as never },
      unavailable: {},
      cursor: 1,
      connection: "polling",
    };
    let order = ["t1", "t2"];
    const host = {
      client: {
        call: async () => {
          throw new ApiError("not_found", "No such artifact", 404);
        },
      },
      queue: { resolve: vi.fn(), has: () => false },
      maxCachedThreads: 30,
      getState: () => state,
      getOrder: () => order,
      setOrder: (next: string[]) => {
        order = next;
      },
      beginRequest: () => ({ epoch: 0, generation: 1, session: 0 }),
      isCurrent: () => true,
      isSameSession: () => true,
      invalidateThread: vi.fn(),
      touch: vi.fn(),
      set: (patch: Partial<SyncState>) => Object.assign(state, patch),
      fail: vi.fn(),
      settle: vi.fn(),
      persist: vi.fn(),
      flushPersist: vi.fn(),
    };
    const out = await new ThreadRefresh(host as never).fetch("t1");
    expect(out.result).toBe("ok");
    expect(state.threads.t1).toBeUndefined();
    expect(order).toEqual(["t2"]);
    expect(state.unavailable.t1?.kind).toBe("not_found");
    expect(host.flushPersist).toHaveBeenCalled();
  });
});
