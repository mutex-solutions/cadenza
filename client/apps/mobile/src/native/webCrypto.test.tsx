import { beforeEach, expect, it, jest } from "@jest/globals";
import { sha256Hex } from "@cadenza/app-transport";
import { addWebCrypto } from "./webCrypto";

/** What the phone's own SHA-256 answers here: the bytes 0 to 31. */
const mockDigest = jest.fn((_algorithm: string, _data: BufferSource) =>
  Promise.resolve(Uint8Array.from({ length: 32 }, (_, i) => i).buffer),
);
jest.mock("expo-crypto", () => ({
  CryptoDigestAlgorithm: { SHA256: "SHA-256" },
  getRandomBytes: (n: number) => new Uint8Array(n).fill(7),
  digest: (algorithm: string, data: BufferSource) => mockDigest(algorithm, data),
}));
beforeEach(() => {
  mockDigest.mockClear();
});

interface Phone {
  crypto?: { getRandomValues(into: Uint8Array): Uint8Array; subtle: Pick<SubtleCrypto, "digest"> };
}

it("gives a phone without Web Crypto the system's random bytes", () => {
  const phone: Phone = {};
  addWebCrypto(phone);
  expect([...phone.crypto!.getRandomValues(new Uint8Array(3))]).toEqual([7, 7, 7]);
});

it("lets the system hash a file, not the app's own JavaScript, which stands still meanwhile", async () => {
  const phone: Phone = {};
  addWebCrypto(phone);
  const hex = await sha256Hex(Uint8Array.of(97, 98, 99), phone.crypto!.subtle);
  expect(hex).toBe("000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f");
  expect(mockDigest.mock.calls.map(([algorithm, data]) => [algorithm, data.byteLength])).toEqual([["SHA-256", 3]]);
});

it("hashes with SHA-256 only", async () => {
  const phone: Phone = {};
  addWebCrypto(phone);
  await expect(phone.crypto!.subtle.digest("SHA-1", new Uint8Array(1))).rejects.toThrow("SHA-256");
  expect(mockDigest).not.toHaveBeenCalled();
});

it("leaves one that is there alone", () => {
  const crypto = { getRandomValues: () => undefined };
  const phone = { crypto };
  addWebCrypto(phone);
  expect(phone.crypto).toBe(crypto);
});
