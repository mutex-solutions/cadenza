// React Native has no Web Crypto. The shared packages take from it their random ids and the hash of a file that goes up,
// so it is given the system's own: SHA-256 in JavaScript takes half a minute for 20 MB, and the app stands still meanwhile.
import * as Crypto from "expo-crypto";
import { randomBytes } from "./randomBytes";

const subtle = {
  digest: (algorithm: string, data: BufferSource): Promise<ArrayBuffer> =>
    algorithm === "SHA-256"
      ? Crypto.digest(Crypto.CryptoDigestAlgorithm.SHA256, data)
      : Promise.reject(new TypeError("Only SHA-256 is here.")),
};

export function addWebCrypto(on: { crypto?: unknown } = globalThis): void {
  const have = on.crypto as { getRandomValues?: unknown } | undefined;
  if (have?.getRandomValues) return;
  const getRandomValues = (into: Uint8Array): Uint8Array => {
    into.set(randomBytes(into.length));
    return into;
  };
  on.crypto = { subtle, ...have, getRandomValues };
}
