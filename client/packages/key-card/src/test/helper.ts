/** The made-up helper of the examples, with its private key: it opens what a screen sent to it. */
import { Chacha20Poly1305 } from "@hpke/chacha20poly1305";
import { CipherSuite } from "@hpke/core";
import { HkdfSha256 } from "@hpke/dhkem-x25519";
import { XWing } from "@hpke/hybridkem-x-wing";
import { sha256 } from "@noble/hashes/sha2.js";
import { concatBytes, hexToBytes } from "@noble/hashes/utils.js";
import { fromBase64, toBase64, utf8 } from "../text.ts";
import { readRequest } from "../wire.ts";
import vectors from "../testdata/vectors.json" with { type: "json" };

/** Opens as the helper does, with the library's own key schedule: nothing of what seals. Gives the padded text. */
export async function openSealed(sealed: string, body = vectors.request): Promise<Uint8Array> {
  const suite = new CipherSuite({ kem: new XWing(), kdf: new HkdfSha256(), aead: new Chacha20Poly1305() });
  const example = [vectors.fill, vectors.otp].find((v) => v.body === body);
  const recipientKey = await suite.kem.deserializePrivateKey(hexToBytes(example?.recipient_seed_hex ?? vectors.recipient_seed_hex));
  const info = concatBytes(utf8("cadenza key answer v3\n"), sha256(utf8(body)));
  const all = fromBase64(sealed)!;
  return new Uint8Array(await suite.open({ recipientKey, info, enc: all.slice(0, 1120) }, all.slice(1120)));
}

/** Read the full ordered answer as the keeper would, without accepting a partial result. */
export function valuesIn(plain: Uint8Array, body: string, duration: number): string[] {
  const request = readRequest(body);
  const header = new DataView(plain.buffer, plain.byteOffset, plain.byteLength);
  if (
    plain.length !== 32793 ||
    typeof request === "string" ||
    ![0, 900, 3600, 86400].includes(duration) ||
    (request.duration === 0 && duration !== 0) ||
    header.getUint32(0) !== duration ||
    plain[8] !== request.fields.length
  )
    throw new Error("invalid header");
  let at = 9;
  const values = request.fields.map(({ kind }) => {
    const size = header.getUint16(at);
    at += 2;
    if (size < (kind === "username" ? 1 : 4) || size > 4096 || at + size > plain.length) throw new Error("invalid size");
    const value = new TextDecoder("utf-8", { fatal: true, ignoreBOM: true }).decode(plain.subarray(at, at + size));
    if (/[\p{Cc}\u2028\u2029]/u.test(value)) throw new Error("invalid field");
    at += size;
    return value;
  });
  if (plain.subarray(at).some((b) => b !== 0)) throw new Error("invalid padding");
  return values;
}

export function keyIn(plain: Uint8Array): string {
  return valuesIn(plain, vectors.request, 3600)[0]!;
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
    const bytes = utf8(form);
    const base64 = toBase64(bytes);
    const url = encodeURIComponent(form);
    const spelled: Record<string, string[]> = {
      [name]: [form],
      [`${name}, URL`]: url === form ? [] : [url],
      [`${name}, hex`]: [hex(bytes)],
      [`${name}, base64`]: [base64, base64.replaceAll("-", "+").replaceAll("_", "/")],
    };
    return Object.entries(spelled).flatMap(([label, variants]) =>
      variants.some((part) => places.some((place) => place.toLowerCase().includes(part.toLowerCase()))) ? [label] : [],
    );
  });
}
