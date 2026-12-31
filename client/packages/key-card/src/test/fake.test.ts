import { it, expect } from "vitest";
import { fakeKeyTools, fakeKeyCard } from "./fake.ts";
it("never seals and keeps pins in memory only", async () => {
  const { pins, store, crypto } = fakeKeyTools();
  await expect(crypto.sealAnswer("{}", ["secret"], 0)).rejects.toThrow("seals nothing");
  const row = { account: "o", machine: "m" };
  const pin = { pub: new Uint8Array(32), server: "https://example.test", user: "local", name: "Studio" };
  await pins.savePin(store, row, pin);
  expect(await pins.readPin(store, row)).toEqual(pin);
  expect(await pins.readPin(fakeKeyTools().store, row)).toBeUndefined();
});

it("gives screens signed waiting rows, but no comparison or answer by default", async () => {
  for (const kind of ["token", "fill", "otp", "passkey"] as const) {
    const { tools, features, row, expected, pin, pair } = fakeKeyCard(kind, true);
    expect(features).toEqual(["agent-keys-v3"]);
    expect(tools.crypto.checkPair(pair.body, pair.sig, expected).ok).toBe(true);
    expect(await tools.pins.readPin(tools.store, expected)).toBeUndefined();
    const check = () => tools.crypto.checkRequest(row.request, row.sig, pin, expected, row.asked);
    expect(check()).toMatchObject({
      ok: true,
      request: { fields: kind === "fill" ? [{ kind: "username" }, { kind: "password" }] : [{ kind }] },
    });
    await expect(tools.crypto.sealAnswer(row.request, ["example"], 0)).rejects.toThrow("seals nothing");
    const off = fakeKeyCard(kind, false);
    expect(off.features).toEqual([]);
    expect(off.tools.crypto.checkRequest(row.request, row.sig, pin, expected, row.asked).ok).toBe(false);
  }
});

it("keeps separate requests and recipients for a sign-in, its code, a token and a passkey", () => {
  const rows = (["fill", "otp", "token", "passkey"] as const).map((kind) => fakeKeyCard(kind, true).row);
  expect(new Set(rows.map((r) => r.id)).size).toBe(4);
  expect(new Set(rows.map((r) => (JSON.parse(r.request) as { key: string }).key)).size).toBe(3);
});
