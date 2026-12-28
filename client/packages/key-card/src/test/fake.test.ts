import { describe, expect, it } from "vitest";
import { strongest } from "../strongest.ts";
import type { Pin } from "../types.ts";
import { fakeKeyTools } from "./fake.ts";

const row = { account: "o_1", machine: "m_1" };
const pin = (over: Partial<Pin> = {}): Pin => ({
  pub: new Uint8Array([1, 2, 3]),
  server: "https://cadenza.example.com",
  name: "Studio",
  user: "lan",
  warn: "no",
  ...over,
});

describe("what a device remembers of a computer", () => {
  it("starts with a comparison, never with a warning", async () => {
    const { pins, store } = fakeKeyTools();
    expect(await pins.savePin(store, row, pin({ warn: "yes" }), "warning")).toBeUndefined();
    expect(await pins.readPin(store, row)).toBeUndefined();
    expect(await pins.savePin(store, row, pin(), "compared")).toEqual(pin());
    expect(await pins.readPin(store, row)).toEqual(pin());
    expect(await pins.readPin(store, { ...row, machine: "m_2" })).toBeUndefined();
  });

  it("never makes the warning of the same helper weaker, and starts anew with another", async () => {
    const { pins, store } = fakeKeyTools();
    await pins.savePin(store, row, pin({ warn: "yes" }), "compared");
    expect((await pins.savePin(store, row, pin({ name: "Desk" }), "compared"))?.warn).toBe("yes");
    expect((await pins.savePin(store, row, pin({ warn: "unknown" }), "warning"))?.warn).toBe("yes");
    const other = pin({ pub: new Uint8Array([9]) });
    expect(await pins.savePin(store, row, other, "compared")).toEqual(other);
  });

  it("changes only the warning for a request, and only for the same helper, server and user", async () => {
    const { pins, store } = fakeKeyTools();
    await pins.savePin(store, row, pin(), "compared");
    for (const other of [{ pub: new Uint8Array([9]) }, { server: "https://other.example.com" }, { user: "minh" }]) {
      expect(await pins.savePin(store, row, pin({ ...other, warn: "yes" }), "warning")).toBeUndefined();
    }
    expect(await pins.readPin(store, row)).toEqual(pin());
    expect(await pins.savePin(store, row, pin({ name: "Not this", warn: "unknown" }), "warning")).toEqual(pin({ warn: "unknown" }));
  });

  it("does not put a warning on a helper compared a moment before", async () => {
    const { pins, store } = fakeKeyTools();
    await pins.savePin(store, row, pin(), "compared");
    const other = pin({ pub: new Uint8Array([9]) });
    const [compared, warned] = await Promise.all([
      pins.savePin(store, row, other, "compared"),
      pins.savePin(store, row, pin({ warn: "yes" }), "warning"),
    ]);
    expect(compared).toEqual(other);
    expect(warned).toBeUndefined();
    expect(await pins.readPin(store, row)).toEqual(other);
  });
});

describe("the stand-ins", () => {
  it("let nothing pass and seal nothing", async () => {
    const { crypto } = fakeKeyTools();
    expect(crypto.checkRequest("{}", "", pin(), { ...row, id: "kr_1" }, 0).ok).toBe(false);
    expect(crypto.checkPair("{}", "", row).ok).toBe(false);
    await expect(crypto.sealAnswer("{}", ["secret"])).rejects.toThrow("seals nothing");
  });

  it("know the strongest warning", () => {
    expect([strongest(), strongest("no", "unknown"), strongest("unknown", "yes", "no")]).toEqual(["no", "unknown", "yes"]);
  });
});
