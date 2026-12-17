/** A fresh random key for one viewer WebView's bridge (lib/hostHtml.ts). */
import * as Crypto from "expo-crypto";

export function newBridgeKey(): string {
  return Array.from(Crypto.getRandomBytes(16), (b) => b.toString(16).padStart(2, "0")).join("");
}
