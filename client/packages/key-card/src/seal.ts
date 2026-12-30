/** Sealing what the person typed, so that only the helper that asked can open it. And the whole of KeyCrypto, together. */
import { Chacha20Poly1305 } from "@hpke/chacha20poly1305";
import { CipherSuite } from "@hpke/core";
import { XWing } from "@hpke/hybridkem-x-wing";
import { sha256 } from "@noble/hashes/sha2.js";
import { concatBytes } from "@noble/hashes/utils.js";
import { OwnHkdf } from "./subtle.ts";
import { isBroken, toBase64, utf8 } from "./text.ts";
import type { Duration, KeyCrypto } from "./types.ts";
import { keyChecks, readRequest } from "./wire.ts";

/** Every answer is as long as every other, so its size says nothing about the key. */
const plainSize = 32793;
/** The duration, when the person answered, and how many values there are. */
const headSize = 9;
const maxValue = 4096;
const sealedSize = 33929;

function putValue(plain: Uint8Array, offset: number, text: string | undefined, username: boolean): number {
  if (
    typeof text !== "string" ||
    text.length > maxValue ||
    isBroken(text) ||
    Array.from(text).length < (username ? 1 : 4) ||
    /[\p{Cc}\u2028\u2029]/u.test(text)
  )
    throw new Error("invalid field");
  const bytes = utf8(text);
  try {
    if (bytes.length > maxValue) throw new Error("invalid size");
    new DataView(plain.buffer, plain.byteOffset).setUint16(offset, bytes.length);
    plain.set(bytes, offset + 2);
    return offset + 2 + bytes.length;
  } finally {
    bytes.fill(0);
  }
}

async function sealFor(body: string, key: Uint8Array, plain: Uint8Array): Promise<string> {
  const suite = new CipherSuite({ kem: new XWing(), kdf: new OwnHkdf(), aead: new Chacha20Poly1305() });
  const recipientPublicKey = await suite.kem.deserializePublicKey(key);
  const info = concatBytes(utf8("cadenza key answer v2\n"), sha256(utf8(body)));
  const { enc, ct } = await suite.seal({ recipientPublicKey, info }, plain);
  const sealed = concatBytes(new Uint8Array(enc), new Uint8Array(ct));
  if (sealed.length !== sealedSize) throw new Error("another size than every answer has");
  return toBase64(sealed);
}

/** Call it only for a body that checkRequest just passed: sealing doesn't ask who signed it. */
async function sealAnswer(body: string, values: string[], duration: Duration): Promise<string> {
  const request = readRequest(body);
  if (
    typeof request === "string" ||
    ![0, 900, 3600, 86400].includes(duration) ||
    duration > request.duration ||
    !Array.isArray(values) ||
    values.length !== request.fields.length ||
    request.fields[0]?.kind === "passkey"
  )
    throw new Error("nothing can be sealed for this request");
  const plain = new Uint8Array(plainSize);
  try {
    const head = new DataView(plain.buffer);
    head.setUint32(0, duration);
    // When it was answered, by this device's clock. The computer counts from the delivery, on its own.
    head.setUint32(4, Math.floor(Date.now() / 1000));
    plain[8] = values.length;
    let offset = headSize;
    for (const [i, field] of request.fields.entries()) offset = putValue(plain, offset, values[i], field.kind === "username");
    return await sealFor(body, request.key, plain);
  } catch {
    // Without the cause: nobody has to wonder what a library put into its error.
    throw new Error("the key could not be sealed");
  } finally {
    plain.fill(0);
  }
}

export const keyCrypto: KeyCrypto = { ...keyChecks, sealAnswer };
