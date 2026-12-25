import { describe, expect, it } from "vitest";
import { keptPageLook } from "./page-look.ts";

function storage() {
  const data = new Map<string, string>();
  return { data, getItem: (k: string) => data.get(k) ?? null, setItem: (k: string, v: string) => void data.set(k, v) };
}

describe("the look chosen for a web page", () => {
  it("is kept by the page's file and read back by another visit", () => {
    const s = storage();
    keptPageLook(() => s).set("a", "original");
    keptPageLook(() => s).set("b", "theme");
    const later = keptPageLook(() => s);
    expect([later.get("a"), later.get("b"), later.get("c")]).toEqual(["original", "theme", undefined]);
    later.set("a", "theme");
    expect(keptPageLook(() => s).get("a")).toBe("theme");
  });

  it("is gone for an open page once the browser's copy is cleared, as signing out does", () => {
    const s = storage();
    const kept = keptPageLook(() => s);
    kept.set("a", "original");
    s.data.clear();
    expect(kept.get("a")).toBeUndefined();
  });

  it("keeps the last hundred pages", () => {
    const s = storage();
    const kept = keptPageLook(() => s);
    for (let i = 0; i < 130; i++) kept.set(`p${i}`, "original");
    const later = keptPageLook(() => s);
    expect(later.get("p29")).toBeUndefined();
    expect(later.get("p30")).toBe("original");
    expect(JSON.parse(s.data.get("cadenza.pageLook")!)).toHaveLength(100);
  });

  it("holds the choice for this visit when the browser stores nothing, and reads no broken list", () => {
    const blocked = keptPageLook(() => {
      throw new Error("blocked");
    });
    blocked.set("a", "original");
    expect(blocked.get("a")).toBe("original");
    expect(blocked.get("b")).toBeUndefined();
    const s = storage();
    for (const broken of ["{", '"x"', '[["a","evil"],[1,"theme"],"x"]']) {
      s.data.set("cadenza.pageLook", broken);
      expect(keptPageLook(() => s).get("a")).toBeUndefined();
    }
  });
});
