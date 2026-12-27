/** Sealing what the person typed, so that only the helper that asked can open it. And the whole of KeyCrypto, together. */
import { Chacha20Poly1305 } from "@hpke/chacha20poly1305";
import { CipherSuite } from "@hpke/core";
import { XWing } from "@hpke/hybridkem-x-wing";
import { sha256 } from "@noble/hashes/sha2.js";
import { concatBytes } from "@noble/hashes/utils.js";
import { OwnHkdf } from "./subtle.ts";
import { isBroken, toBase64, utf8 } from "./text.ts";
import type { KeyCrypto } from "./types.ts";
import { checkPair, checkRequest, readRequest } from "./wire.ts";

/** Every answer is as long as every other, so its size says nothing about the key. */
const plainSize = 1024;
const maxValue = 512;
const sealedSize = 2160;

/** Something, not too long, and no letter that ends a header. */
const fits = (value: Uint8Array) => value.length > 0 && value.length <= maxValue && value.every((byte) => byte >= 0x20);

async function sealFor(body: string, key: Uint8Array, plain: Uint8Array): Promise<string> {
  const suite = new CipherSuite({ kem: new XWing(), kdf: new OwnHkdf(), aead: new Chacha20Poly1305() });
  const recipientPublicKey = await suite.kem.deserializePublicKey(key);
  const info = concatBytes(utf8("cadenza key answer v1\n"), sha256(utf8(body)));
  const { enc, ct } = await suite.seal({ recipientPublicKey, info }, plain);
  const sealed = concatBytes(new Uint8Array(enc), new Uint8Array(ct));
  if (sealed.length !== sealedSize) throw new Error("another size than every answer has");
  return toBase64(sealed);
}

/** Call it only for a body that checkRequest just passed: sealing doesn't ask who signed it. */
async function sealAnswer(body: string, values: string[]): Promise<string> {
  const request = readRequest(body);
  const [text] = values;
  if (typeof request === "string" || values.length !== 1 || typeof text !== "string" || isBroken(text)) {
    throw new Error("nothing can be sealed for this request");
  }
  const value = utf8(text);
  const plain = new Uint8Array(plainSize);
  try {
    if (!fits(value)) throw new Error("not a value a key can have");
    plain.set([value.length >> 8, value.length & 0xff]);
    plain.set(value, 2);
    return await sealFor(body, request.key, plain);
  } catch {
    // Without the cause: nobody has to wonder what a library put into its error.
    throw new Error("the key could not be sealed");
  } finally {
    value.fill(0);
    plain.fill(0);
  }
}

export const keyCrypto: KeyCrypto = { checkRequest, checkPair, sealAnswer };
