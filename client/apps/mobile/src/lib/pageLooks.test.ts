import { describe, expect, it } from "vitest";
import { forgetPageLooks, keepPageLook, readPageLooks } from "./pageLooks";
import { STORE_KEYS } from "./storeKeys";

function store(data: Record<string, string> = {}) {
  return {
    data,
    getItemAsync: async (k: string) => data[k] ?? null,
    setItemAsync: async (k: string, v: string) => void (data[k] = v),
    deleteItemAsync: async (k: string) => void delete data[k],
  };
}
const sha = (n: number) => n.toString(16).padStart(64, "0");

describe("the look chosen for a web page, on the phone", () => {
  it("is kept by the page's file and read back", async () => {
    const s = store();
    await keepPageLook(s, sha(1), "original");
    await keepPageLook(s, sha(2), "theme");
    await keepPageLook(s, sha(1), "theme");
    expect(await readPageLooks(s)).toEqual({ [sha(1)]: "theme", [sha(2)]: "theme" });
  });

  it("keeps the last twenty, in under two kilobytes", async () => {
    const s = store();
    for (let i = 0; i < 25; i++) await keepPageLook(s, sha(i), "original");
    const kept = await readPageLooks(s);
    expect(Object.keys(kept)).toHaveLength(20);
    expect(kept[sha(4)]).toBeUndefined();
    expect(kept[sha(5)]).toBe("original");
    expect(s.data[STORE_KEYS.pageLook]!.length).toBeLessThan(2000);
  });

  it("keeps two choices made at the same moment", async () => {
    const s = store();
    await Promise.all([keepPageLook(s, sha(1), "theme"), keepPageLook(s, sha(2), "original")]);
    expect(await readPageLooks(s)).toEqual({ [sha(1)]: "theme", [sha(2)]: "original" });
  });

  it("leaves the list as it is when it can't be read just now", async () => {
    const s = store();
    await keepPageLook(s, sha(1), "theme");
    await keepPageLook({ ...s, getItemAsync: () => Promise.reject(new Error("locked")) }, sha(2), "original");
    expect(await readPageLooks(s)).toEqual({ [sha(1)]: "theme" });
  });

  it("forgets also the choice that was being kept, and says when it can't", async () => {
    const s = store();
    await Promise.all([keepPageLook(s, sha(1), "original"), forgetPageLooks(s)]);
    expect(await readPageLooks(s)).toEqual({});
    const stuck = { ...s, deleteItemAsync: () => Promise.reject(new Error("storage is busy")) };
    await expect(forgetPageLooks(stuck)).rejects.toThrow("storage is busy");
    await keepPageLook(s, sha(2), "theme");
    expect(await readPageLooks(s)).toEqual({ [sha(2)]: "theme" });
  });

  it("reads nothing from a broken or blocked store", async () => {
    for (const raw of ["{", '"x"', '[["short","theme"],["' + sha(1) + '","evil"],5]'])
      expect(await readPageLooks(store({ [STORE_KEYS.pageLook]: raw }))).toEqual({});
    const blocked = { ...store(), getItemAsync: () => Promise.reject(new Error("locked")) };
    expect(await readPageLooks(blocked)).toEqual({});
  });
});
