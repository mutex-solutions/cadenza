import { afterEach, describe, expect, it, vi } from "vitest";
import { PlainError } from "@cadenza/app-transport";
import { keyPins } from "./pin.ts";
import type { Pin, PinStore } from "./types.ts";

const row = { account: "o_1", machine: "m_1" };
const NAME = "cadenza.key-pin.o_1.m_1";
const KEY = Uint8Array.from({ length: 32 }, (_, i) => i * 8);
const OTHER = KEY.map((b) => b ^ 1);
const pin = (over: Partial<Pin> = {}): Pin => ({
  pub: KEY,
  server: "https://a.example",
  name: "Studio",
  user: "dana",

  ...over,
});
const { readPin, savePin } = keyPins;

function memory(kept: Record<string, string> = {}) {
  const held = new Map(Object.entries(kept));
  const store: PinStore = {
    get: async (k) => held.get(k),
    set: async (k, v) => void held.set(k, v),
    remove: async (k) => void held.delete(k),
  };
  return { store, held };
}

const gate = () => {
  let open = () => {};
  const passed = new Promise<void>((resolve) => (open = resolve));
  return { open, passed };
};

afterEach(() => vi.unstubAllGlobals());

describe("what a device keeps of a computer", () => {
  it("pins only this account and machine and deletes in order", async () => {
    const { store } = memory();
    await savePin(store, row, pin());
    expect(await readPin(store, row)).toEqual(pin());
    expect(await readPin(store, { ...row, machine: "another" })).toBeUndefined();
    await Promise.all([savePin(store, row, pin()), keyPins.deletePin(store, row)]);
    expect(await readPin(store, row)).toBeUndefined();
  });
  it("is no pin when it was changed or cut off", async () => {
    const { store, held } = memory();
    await savePin(store, row, pin());
    const good = held.get(NAME) ?? "";
    const { pub: _, ...without } = JSON.parse(good) as Record<string, unknown>;
    const changes = [
      ["", "null", "[]", "5", '"x"', good.slice(0, -1), JSON.stringify(without)],
      ['"pub":"00', '"pub":"'],
      ['"pub":"00', '"pub":"0g'],
      ['"server":"https://a.example"', '"server":""'],
      ['"name":"Studio"', '"name":""'],
      ['"name":"Studio"', '"name":7'],
      ['"user":"dana"', '"user":null'],
    ];
    const [whole = [], ...parts] = changes;
    for (const raw of [...whole, ...parts.map(([from = "", to = ""]) => good.replace(from, to))]) {
      expect(raw).not.toBe(good);
      held.set(NAME, raw);
      expect([raw, await readPin(store, row)]).toEqual([raw, undefined]);
    }
  });

  it("has a name a phone's secure store takes, and one of its own", async () => {
    const { store, held } = memory();
    await savePin(store, row, pin());
    expect([...held.keys()]).toEqual([NAME]);
    expect(NAME).toMatch(/^[\w.-]+$/);
    // A server names the rows: no name of its may be the name of another row.
    for (const bad of ["", "m_1.x", "m 1", "../m_1", "m_1\n", "m".repeat(65)]) {
      await expect(readPin(store, { ...row, machine: bad })).rejects.toThrow("not an id");
      await expect(savePin(store, { ...row, account: bad }, pin())).rejects.toThrow("not an id");
    }
  });

  it("is not said to be kept when it is not", async () => {
    const { store } = memory();
    await expect(savePin(store, row, pin({ name: "" }))).rejects.toThrow("read again");
    await expect(savePin(store, row, pin({ pub: KEY.slice(1) }))).rejects.toThrow("read again");
    expect(await readPin(store, row)).toBeUndefined();
    const failing = { ...store, set: () => Promise.reject(new Error("full")) };
    await expect(savePin(failing, row, pin())).rejects.toThrow("full");
    expect(await savePin(store, row, pin())).toEqual(pin()); // a failed write holds nobody up
  });
});

async function comparedDuringDeletion(other: typeof keyPins): Promise<Pin | undefined> {
  const { store } = memory();
  await savePin(store, row, pin());
  const read = gate();
  const release = gate();
  const slow: PinStore = {
    ...store,
    async remove(k) {
      read.open();
      await release.passed;
      await store.remove(k);
    },
  };
  const deletion = keyPins.deletePin(slow, row);
  await read.passed;
  let compared = false;
  const comparison = other.savePin(store, row, pin({ pub: OTHER, name: "New" })).then(() => (compared = true));
  for (let i = 0; i < 50; i++) await new Promise((next) => setTimeout(next)); // every turn it could have used
  expect(compared).toBe(false);
  release.open();
  await Promise.all([deletion, comparison]);
  return readPin(store, row);
}

describe("two writes of one pin", () => {
  it("wait for each other in a browser, also from another tab", async () => {
    vi.resetModules();
    const { keyPins: tab } = await import("./pin.ts"); // shares nothing with this one but the browser
    expect(tab).not.toBe(keyPins);
    expect(globalThis.navigator.locks).toBeDefined();
    expect(await comparedDuringDeletion(tab)).toEqual(pin({ pub: OTHER, name: "New" }));
  });

  it("wait for each other on a phone, which has no locks", async () => {
    vi.stubGlobal("navigator", {});
    expect(await comparedDuringDeletion(keyPins)).toEqual(pin({ pub: OTHER, name: "New" }));
  });

  it("let a third one on a phone wait for the second", async () => {
    vi.stubGlobal("navigator", {});
    const { store } = memory();
    const read = gate();
    const release = gate();
    const slow: PinStore = {
      ...store,
      async set(k, v) {
        read.open();
        await release.passed;
        await store.set(k, v);
      },
    };
    const first = savePin(store, row, pin());
    const second = savePin(slow, row, pin({ name: "Second" }));
    await first;
    await read.passed;
    const third = savePin(store, row, pin({ name: "Third" }));
    for (let i = 0; i < 50; i++) await new Promise((next) => setTimeout(next)); // every turn it could have used
    expect((await readPin(store, row))?.name).toBe("Studio");
    release.open();
    await Promise.all([second, third]);
    expect((await readPin(store, row))?.name).toBe("Third");
  });

  it("are refused in a browser without locks", async () => {
    vi.stubGlobal("navigator", {});
    vi.stubGlobal("document", {});
    const { store, held } = memory();
    const error = await savePin(store, row, pin()).catch((e: unknown) => e);
    // A sentence for the person, not only a line for the log.
    expect(error).toBeInstanceOf(PlainError);
    expect(error).toMatchObject({ message: "This browser can't keep this safely. Update the browser, then try again." });
    expect(held.size).toBe(0);
  });
});

it("whatever is kept reads as a whole pin or as none", async () => {
  // Pieces of a real one in any order, from a fixed seed.
  let seed = 1;
  const next = (n: number) => (seed = (seed * 48271) % 2147483647) % n;
  const { store, held } = memory();
  await savePin(store, row, pin());
  const good = held.get(NAME) ?? "";
  for (let i = 0; i < 20_000; i++) {
    const [a, b] = [next(good.length), next(good.length)];
    const raw = [good.slice(0, a), ['"', "{", "0", "null", "\\u0000", ""][next(6)], good.slice(b)].join("");
    held.set(NAME, raw);
    const kept = await readPin(store, row);
    if (kept) {
      expect([kept.server, kept.name, kept.user].every((s) => typeof s === "string" && s)).toBe(true);
    }
  }
});

it("keeps each server's comparison apart, including one from before separate names", async () => {
  const { store } = memory();
  const a = { ...row, server: pin().server };
  const b = { ...row, server: "https://b.example" };
  await savePin(store, row, pin());
  expect(await readPin(store, b)).toBeUndefined();
  await keyPins.deletePin(store, b);
  expect(await readPin(store, a)).toEqual(pin());
  const second = pin({ server: b.server, pub: OTHER });
  await savePin(store, b, second);
  expect(await readPin(store, a)).toEqual(pin());
  await keyPins.deletePin(store, a);
  expect(await readPin(store, a)).toBeUndefined();
  expect(await readPin(store, b)).toEqual(second);
});
