/** A fresh random key the app binds one emailed-code sign-in to: the code works only with it. */
import * as Crypto from "expo-crypto";

export function newAppKey(): string {
  return Array.from(Crypto.getRandomBytes(32), (b) => b.toString(16).padStart(2, "0")).join("");
}
