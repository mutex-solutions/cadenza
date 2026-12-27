/**
 * The phone has no Web Crypto beyond random bytes, and the sealing library derives its keys with it. This gives that one
 * part of the library the three calls it makes, on every device, and leaves the device's own crypto as it is.
 */
import { HkdfSha256 } from "@hpke/dhkem-x25519";
import { hkdf } from "@noble/hashes/hkdf.js";
import { hmac } from "@noble/hashes/hmac.js";
import { sha256 } from "@noble/hashes/sha2.js";

interface Held {
  name: "HMAC" | "HKDF";
  raw: Uint8Array;
}

const refuse = (): never => {
  throw new Error("not a call this device can do");
};

/** @internal Exported for its tests. */
export const subtle = {
  async importKey(format: string, raw: ArrayBuffer, how: string | { name: string; hash?: string }): Promise<Held> {
    const { name, hash } = typeof how === "string" ? { name: how, hash: "SHA-256" } : how;
    if (format !== "raw" || hash !== "SHA-256" || (name !== "HMAC" && name !== "HKDF")) return refuse();
    return { name, raw: new Uint8Array(raw).slice() };
  },
  async sign(how: string, key: Held, data: ArrayBuffer | Uint8Array): Promise<ArrayBuffer> {
    if (how !== "HMAC" || key.name !== how) return refuse();
    return hmac(sha256, key.raw, new Uint8Array(data)).slice().buffer;
  },
  async deriveBits(how: { name: string; hash: string; salt: ArrayBuffer; info: ArrayBuffer }, key: Held, bits: number) {
    if (how.name !== "HKDF" || key.name !== how.name || how.hash !== "SHA-256" || bits % 8 !== 0) return refuse();
    return hkdf(sha256, key.raw, new Uint8Array(how.salt), new Uint8Array(how.info), bits / 8).slice().buffer;
  },
};

/** HKDF with SHA-256 for the sealing library, without Web Crypto. */
export class OwnHkdf extends HkdfSha256 {
  protected override _api = subtle as unknown as SubtleCrypto;
}
