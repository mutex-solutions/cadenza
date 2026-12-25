import { expect, it } from "vitest";
import { KeptMap } from "./keptMap";

const text = (v: unknown) => (typeof v === "string" ? v : undefined);

function setup() {
  const data = new Map([["k.home", JSON.stringify([["old", "Monday"]])]]);
  const state = { locked: true };
  const store = {
    getItemAsync: async (k: string) => {
      if (state.locked) throw new Error("locked");
      return data.get(k) ?? null;
    },
    setItemAsync: async (k: string, v: string) => void data.set(k, v),
    deleteItemAsync: async (k: string) => void data.delete(k),
  };
  return { data, state, store, map: new KeptMap<string>((s) => `k.${s}`, text) };
}

it("knows that it could not read what is in store, and reads it when asked again", async () => {
  const { state, store, map } = setup();
  await map.load(store, "home");
  expect(await map.readable("home")).toBe(false);
  state.locked = false;
  expect(await map.readable("home")).toBe(true);
  expect(map.all("home")).toEqual([["old", "Monday"]]);
});

it("never writes over what it could not read", async () => {
  const { data, state, store, map } = setup();
  await map.load(store, "home");
  map.set("home", "new", "Tuesday");
  await expect(map.saved("home")).rejects.toThrow();
  expect(JSON.parse(data.get("k.home") ?? "")).toEqual([["old", "Monday"]]);
  state.locked = false;
  map.set("home", "new", "Wednesday");
  await map.saved("home");
  await map.saved("home");
  expect(JSON.parse(data.get("k.home") ?? "")).toEqual([
    ["old", "Monday"],
    ["new", "Wednesday"],
  ]);
});

it("deletes also what it could not read when the person leaves the source", async () => {
  const { data, store, map } = setup();
  await map.load(store, "home");
  await map.forget("home");
  expect(data.has("k.home")).toBe(false);
  expect(await map.readable("home")).toBe(true);
});
