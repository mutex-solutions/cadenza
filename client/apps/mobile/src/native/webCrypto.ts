// React Native has no Web Crypto. The shared packages take their random ids from it, so it is given the system's own.
import { randomBytes } from "./randomBytes";

export function addWebCrypto(on: { crypto?: unknown } = globalThis): void {
  const have = on.crypto as { getRandomValues?: unknown } | undefined;
  if (have?.getRandomValues) return;
  const getRandomValues = (into: Uint8Array): Uint8Array => {
    into.set(randomBytes(into.length));
    return into;
  };
  on.crypto = { ...have, getRandomValues };
}
