import { expect, it } from "vitest";
import { KeptMap } from "./keptMap";
import { signInKey } from "./storeKeys";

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

it("reads back only what was written under the sign-in there is, and writes over another's", async () => {
  for (const next of ["ana-1", "ben-1"]) {
    const { data, state, store, map } = setup();
    state.locked = false;
    data.clear();
    data.set(signInKey("home"), "ana-1");
    await map.load(store, "home");
    map.set("home", "q1", "Ana's");
    await map.saved("home");
    data.set(signInKey("home"), next);
    const again = new KeptMap<string>((s) => `k.${s}`, text);
    await again.load(store, "home");
    await again.saved("home");
    const same = next === "ana-1";
    expect(again.all("home")).toEqual(same ? [["q1", "Ana's"]] : []);
    // Reading deletes nothing.
    expect(data.get("k.home")).toContain("Ana's");
    again.set("home", "q2", "now");
    await again.saved("home");
    expect(data.get("k.home")?.includes("Ana's")).toBe(same);
  }
});

/** Ana's answer in store, `next` signed in by now, and a phone that can't read that while `busy`. */
async function left(next: string) {
  const { data, state, store, map } = setup();
  state.locked = false;
  data.clear();
  data.set(signInKey("home"), "ana-1");
  await map.load(store, "home");
  map.set("home", "q1", "Ana's");
  await map.saved("home");
  data.set(signInKey("home"), next);
  const phone = { busy: true };
  const getItemAsync = async (k: string) => {
    if (phone.busy && k === signInKey("home")) throw new Error("busy");
    return store.getItemAsync(k);
  };
  return { data, phone, store, unsure: { ...store, getItemAsync }, again: () => new KeptMap<string>((s) => `k.${s}`, text) };
}

it("an answer left by another sign-in is not shown when a later launch can't read who is signed in", async () => {
  const w = await left("ben-1");
  const first = w.again();
  await first.load(w.store, "home");
  await first.saved("home");
  expect(first.all("home")).toEqual([]);
  const second = w.again();
  await second.load(w.unsure, "home");
  expect(second.all("home")).toEqual([]);
});

it("an answer waits while the phone can't read who is signed in: it is not written over, and comes back when asked for", async () => {
  const w = await left("ana-1");
  const map = w.again();
  await map.load(w.unsure, "home");
  map.set("home", "q2", "new");
  await expect(map.saved("home")).rejects.toThrow();
  expect(w.data.get("k.home")).toContain("Ana's");
  expect(w.data.get("k.home")).not.toContain("new");
  w.phone.busy = false;
  const back = new Promise<void>((done) => void map.subscribe(done));
  expect(map.get("home", "q1")).toBeUndefined();
  await back;
  expect(map.all("home")).toEqual([
    ["q1", "Ana's"],
    ["q2", "new"],
  ]);
  await map.saved("home");
  expect(w.data.get("k.home")).toContain("new");
});
