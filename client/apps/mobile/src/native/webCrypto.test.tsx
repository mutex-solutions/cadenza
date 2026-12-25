import { expect, it, jest } from "@jest/globals";
import { addWebCrypto } from "./webCrypto";

jest.mock("expo-crypto", () => ({ getRandomBytes: (n: number) => new Uint8Array(n).fill(7) }));

it("gives a phone without Web Crypto the system's random bytes", () => {
  const phone: { crypto?: { getRandomValues(into: Uint8Array): Uint8Array } } = {};
  addWebCrypto(phone);
  expect([...phone.crypto!.getRandomValues(new Uint8Array(3))]).toEqual([7, 7, 7]);
});

it("leaves one that is there alone", () => {
  const crypto = { getRandomValues: () => undefined };
  const phone = { crypto };
  addWebCrypto(phone);
  expect(phone.crypto).toBe(crypto);
});
