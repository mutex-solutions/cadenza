import { describe, expect, it } from "vitest";
import { subtle } from "./subtle.ts";

const bytes = (...b: number[]) => Uint8Array.from(b).buffer;
const real = globalThis.crypto.subtle;

describe("the calls the sealing library makes", () => {
  it("answer as the browser's own do", async () => {
    for (const size of [1, 32, 100]) {
      const raw = new Uint8Array(size).fill(size).buffer;
      const data = new Uint8Array([1, 2, 3, 4]).subarray(1);
      const how = { name: "HMAC", hash: "SHA-256" };
      const mine = await subtle.sign("HMAC", await subtle.importKey("raw", raw, how), data);
      expect(new Uint8Array(mine)).toEqual(
        new Uint8Array(await real.sign("HMAC", await real.importKey("raw", raw, how, false, ["sign"]), data)),
      );
      const derive = { name: "HKDF", hash: "SHA-256", salt: bytes(9), info: bytes(8, 7) };
      const got = await subtle.deriveBits(derive, await subtle.importKey("raw", raw, "HKDF"), 352);
      expect(new Uint8Array(got)).toEqual(
        new Uint8Array(await real.deriveBits(derive, await real.importKey("raw", raw, "HKDF", false, ["deriveBits"]), 352)),
      );
    }
  });

  it("refuse everything else", async () => {
    const hmacKey = await subtle.importKey("raw", bytes(1), { name: "HMAC", hash: "SHA-256" });
    const hkdfKey = await subtle.importKey("raw", bytes(1), "HKDF");
    const how = { name: "HKDF", hash: "SHA-256", salt: bytes(), info: bytes() };
    for (const call of [
      () => subtle.importKey("jwk", bytes(1), "HKDF"),
      () => subtle.importKey("raw", bytes(1), "AES-GCM"),
      () => subtle.importKey("raw", bytes(1), { name: "HMAC", hash: "SHA-512" }),
      () => subtle.importKey("raw", bytes(1), { name: "HMAC" }),
      () => subtle.sign("RSA-PSS", hmacKey, bytes(1)),
      () => subtle.sign("HMAC", hkdfKey, bytes(1)),
      () => subtle.deriveBits(how, hmacKey, 256),
      () => subtle.deriveBits({ ...how, name: "PBKDF2" }, hkdfKey, 256),
      () => subtle.deriveBits({ ...how, hash: "SHA-512" }, hkdfKey, 256),
      () => subtle.deriveBits(how, hkdfKey, 255),
    ]) {
      await expect(call()).rejects.toThrow("not a call");
    }
  });
});
