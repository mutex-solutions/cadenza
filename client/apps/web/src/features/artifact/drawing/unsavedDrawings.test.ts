// What this browser keeps of a drawing when it is nearly full.
import { expect, it, vi } from "vitest";
import { device, storedAs } from "./unsavedDrawings.ts";

const storage = Object.getPrototypeOf(localStorage) as Storage;
const { setItem } = storage;
// Before anything uses the storage: happy-dom holds on to the method it had then.
const full = vi.spyOn(storage, "setItem").mockImplementation(function (this: Storage, key: string, value: string) {
  if (value.includes("first")) throw new Error("full");
  setItem.call(this, key, value);
});

it("keeps the newest strokes when there is no room for what was sent as well", () => {
  const scene = (text: string) => ({ elements: [{ type: "text", text }], files: {} }) as never;
  const store = device("home", "t9");
  const now = { scene: scene("newest"), title: "", version: 1, retry: "r2" };
  const sent = { title: "", version: 1, retry: "r1" };
  expect(store.keep({ ...now, sent: { ...sent, scene: scene("first") } })).toBe(true);
  expect(full).toHaveBeenCalledTimes(2);
  expect(store.read()).toEqual({ ...now, sent });
});

it("forgets which stored drawing came from a place once something else is kept there", () => {
  const store = device("home", "new");
  storedAs.set(store.name, "t1");
  store.keep({ scene: { elements: [], files: {} }, title: "", version: 0, retry: "r3" });
  store.clear();
  expect(storedAs.has(store.name)).toBe(false);
});
