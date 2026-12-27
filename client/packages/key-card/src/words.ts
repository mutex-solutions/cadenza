import { sha256 } from "@noble/hashes/sha2.js";
import type { KeyPair } from "./types.ts";
import { wordlist } from "./wordlist.ts";

/**
 * The eight words the person compares with the computer's screen: 88 bits of who the helper is and where it belongs,
 * 11 for each word, the first bit first. The helper makes the same ones.
 */
export function words(pair: KeyPair): string[] {
  const hash = sha256
    .create()
    .update(new TextEncoder().encode(`cadenza key words v1\n${pair.server}\n${pair.account}\n${pair.machine}\n${pair.user}\n`))
    .update(pair.public)
    .digest();
  const bits = Array.from(hash, (byte) => byte.toString(2).padStart(8, "0")).join("");
  return Array.from({ length: 8 }, (_, i) => wordlist[parseInt(bits.slice(i * 11, (i + 1) * 11), 2)] ?? "");
}
