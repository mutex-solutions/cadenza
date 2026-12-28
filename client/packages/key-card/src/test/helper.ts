/** The made-up helper of the examples, with its private key: it opens what a screen sent to it. */
import { Chacha20Poly1305 } from "@hpke/chacha20poly1305";
import { CipherSuite } from "@hpke/core";
import { HkdfSha256 } from "@hpke/dhkem-x25519";
import { XWing } from "@hpke/hybridkem-x-wing";
import { sha256 } from "@noble/hashes/sha2.js";
import { concatBytes, hexToBytes } from "@noble/hashes/utils.js";
import { fromBase64, toBase64, utf8 } from "../text.ts";
import vectors from "../testdata/vectors.json";

/** Opens as the helper does, with the library's own key schedule: nothing of what seals. Gives the padded text. */
export async function openSealed(sealed: string, body = vectors.request): Promise<Uint8Array> {
  const suite = new CipherSuite({ kem: new XWing(), kdf: new HkdfSha256(), aead: new Chacha20Poly1305() });
  const recipientKey = await suite.kem.deserializePrivateKey(hexToBytes(vectors.recipient_seed_hex));
  const info = concatBytes(utf8("cadenza key answer v1\n"), sha256(utf8(body)));
  const all = fromBase64(sealed)!;
  return new Uint8Array(await suite.open({ recipientKey, info, enc: all.slice(0, 1120) }, all.slice(1120)));
}

/** The key in an opened answer: two bytes of length, the key, and nothing but zeros up to 1,024 bytes. */
export function keyIn(plain: Uint8Array): string {
  const size = (plain[0]! << 8) | plain[1]!;
  if (plain.length !== 1024 || plain.subarray(2 + size).some((b) => b !== 0)) throw new Error("not padded as every answer is");
  return new TextDecoder().decode(plain.subarray(2, 2 + size));
}

const hex = (bytes: Uint8Array) => Array.from(bytes, (b) => b.toString(16).padStart(2, "0")).join("");

/**
 * How a key stands readable in what was sent: as text, hex or base64, forwards or backwards, bare or with something
 * around it. It looks into the base64 of what was sent too, which finds a key at any place there. None may.
 */
export function formsIn(sent: string, key: string): string[] {
  const parts = [...sent.matchAll(/[\w-]{16,}/g)].map(([part]) => fromBase64(part) ?? new Uint8Array());
  const places = [sent, ...parts.map((bytes) => Array.from(bytes, (b) => String.fromCharCode(b)).join(""))];
  const forms = { plain: key, reversed: [...key].reverse().join("") };
  return Object.entries(forms).flatMap(([name, form]) => {
    const spelled = { [name]: form, [`${name}, hex`]: hex(utf8(form)), [`${name}, base64`]: toBase64(utf8(form)) };
    return Object.keys(spelled).filter((k) => places.some((place) => place.toLowerCase().includes(spelled[k]!.toLowerCase())));
  });
}
