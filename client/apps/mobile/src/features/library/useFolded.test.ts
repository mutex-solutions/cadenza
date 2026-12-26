import { describe, expect, it, vi } from "vitest";
import type { SecureStoreLike } from "../../lib/session";
import { FOLDS_KEPT, FoldStore } from "./useFolded";

vi.mock("../../native/secureStore", () => ({ secureStore: {} }));

const KEY = "cadenza.library.folded";

function memory(initial: Record<string, string> = {}, broken = false): SecureStoreLike & { data: Map<string, string> } {
  const data = new Map(Object.entries(initial));
  const fail = () => Promise.reject(new Error("locked"));
  return {
    data,
    getItemAsync: async (k) => (broken ? fail() : (data.get(k) ?? null)),
    setItemAsync: async (k, v) => (broken ? fail() : void data.set(k, v)),
    deleteItemAsync: async (k) => void data.delete(k),
  };
}

describe("FoldStore", () => {
  it("does not wake the library when no groups were folded", async () => {
    const store = new FoldStore(memory());
    const changed = vi.fn();
    store.subscribe(changed);
    await store.load();
    expect(changed).not.toHaveBeenCalled();
    await store.toggle("one");
    await store.toggle("one");
    expect(changed).toHaveBeenCalledTimes(2);
  });
  it("keeps what you folded for the next start, and opens it on a second tap", async () => {
    const store = memory();
    const first = new FoldStore(store);
    await first.toggle("home/m:m1");
    await first.toggle("home/yours");
    const next = new FoldStore(store);
    await next.load();
    expect(next.getState()).toEqual(["home/m:m1", "home/yours"]);
    await next.toggle("home/m:m1");
    expect(next.getState()).toEqual(["home/yours"]);
    expect(store.data.get(KEY)).toBe('["home/yours"]');
  });
  it("keeps the saved folds when a heading is tapped before they are read", async () => {
    const s = new FoldStore(memory({ [KEY]: '["home/yours"]' }));
    await s.toggle("home/m:m1");
    expect(s.getState()).toEqual(["home/yours", "home/m:m1"]);
  });
  it("starts with everything open when the saved list is unreadable, and still folds", async () => {
    for (const raw of ["not json", '{"a":1}', "[1,null]"]) {
      const s = new FoldStore(memory({ [KEY]: raw }));
      await s.load();
      expect(s.getState()).toEqual([]);
    }
    const s = new FoldStore(memory({}, true));
    await s.toggle("home/yours");
    expect(s.getState()).toEqual(["home/yours"]);
  });
  it("lets the oldest fold go past the limit", async () => {
    const s = new FoldStore(memory());
    for (let i = 0; i <= FOLDS_KEPT; i++) await s.toggle(`home/m:${i}`);
    expect(s.getState()).toHaveLength(FOLDS_KEPT);
    expect(s.getState()).not.toContain("home/m:0");
  });
});
