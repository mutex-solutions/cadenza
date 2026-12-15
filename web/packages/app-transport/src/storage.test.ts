import "fake-indexeddb/auto";
import { describe, expect, it } from "vitest";
import { indexedDBStorage, memoryStorage } from "./storage.ts";

describe("storage", () => {
  it("memory storage copies values", async () => {
    const s = memoryStorage();
    const v = { a: [1] };
    await s.set("k", v);
    v.a.push(2);
    expect(await s.get("k")).toEqual({ a: [1] });
    await s.delete("k");
    expect(await s.get("k")).toBeUndefined();
  });
  it("IndexedDB storage round-trips", async () => {
    const s = indexedDBStorage("test-db");
    await s.set("x", { n: 1 });
    expect(await s.get("x")).toEqual({ n: 1 });
    // A second instance sees the same data.
    expect(await indexedDBStorage("test-db").get("x")).toEqual({ n: 1 });
    await s.delete("x");
    expect(await s.get("x")).toBeUndefined();
  });
  it("falls back to memory without IndexedDB", async () => {
    const s = indexedDBStorage("none", null);
    await s.set("x", 1);
    expect(await s.get("x")).toBe(1);
  });
});
