import { expect, it, vi } from "vitest";
import type { SecureStoreLike } from "../../lib/session";
import { STORE_KEYS } from "../../lib/storeKeys";
import { pinsIn } from "./pinStore";

vi.mock("../../native/secureStore", () => ({ secureStore: {} }));

const [ONE, TWO] = [`${"cadenza.key-pin."}o_1.m_1`, `${"cadenza.key-pin."}o_1.m_2`];

/** Each call takes a turn of the loop, as the phone's own does. */
function phone(kept: Record<string, string> = {}) {
  const data = new Map(Object.entries(kept));
  const log: string[] = [];
  const store: SecureStoreLike = {
    getItemAsync: async (k) => (await Promise.resolve(), data.get(k) ?? null),
    setItemAsync: async (k, v) => (await Promise.resolve(), log.push(k), void data.set(k, v)),
    deleteItemAsync: async (k) => void data.delete(k),
  };
  return { store, data, log, names: () => JSON.parse(data.get(STORE_KEYS.keyPins) ?? "[]") as string[] };
}

it("reads back what it kept, nothing for what isn't there, and forgets", async () => {
  const { store } = phone();
  const pins = pinsIn(store);
  expect(await pins.get(ONE)).toBeUndefined();
  await pins.set(ONE, "a");
  expect(await pins.get(ONE)).toBe("a");
  await pins.remove(ONE);
  expect(await pins.get(ONE)).toBeUndefined();
});

it("lists every name once, also of two kept at the same moment", async () => {
  const { store, names } = phone();
  const pins = pinsIn(store);
  await Promise.all([pins.set(ONE, "a"), pins.set(TWO, "b")]);
  await pins.set(ONE, "c");
  expect(names()).toEqual([ONE, TWO]);
});

it("lists the name before it keeps the pin, so none is ever there that a new install can't find", async () => {
  const { store, log, data } = phone();
  await pinsIn(store).set(ONE, "a");
  expect(log).toEqual([STORE_KEYS.keyPins, ONE]);
  const full = { ...store, setItemAsync: () => Promise.reject(new Error("full")) };
  await expect(pinsIn(full).set(TWO, "b")).rejects.toThrow("full");
  expect(data.has(TWO)).toBe(false);
});

it("goes on after a write that failed, and starts a new list when the old one is broken", async () => {
  const { store, names } = phone({ [STORE_KEYS.keyPins]: "{" });
  let fails = true;
  const pins = pinsIn({ ...store, setItemAsync: (k, v) => (fails ? Promise.reject(new Error("full")) : store.setItemAsync(k, v)) });
  await expect(pins.set(ONE, "a")).rejects.toThrow("full");
  fails = false;
  await pins.set(TWO, "b");
  expect(names()).toEqual([TWO]);
});
