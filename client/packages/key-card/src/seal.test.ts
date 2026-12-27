import { Chacha20Poly1305 } from "@hpke/chacha20poly1305";
import { CipherSuite } from "@hpke/core";
import { HkdfSha256 } from "@hpke/dhkem-x25519";
import { XWing } from "@hpke/hybridkem-x-wing";
import { sha256 } from "@noble/hashes/sha2.js";
import { concatBytes, hexToBytes } from "@noble/hashes/utils.js";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { keyCrypto } from "./seal.ts";
import { fromBase64, utf8 } from "./text.ts";
import vectors from "./testdata/vectors.json";
import { checkPair, checkRequest } from "./wire.ts";

const { sealAnswer } = keyCrypto;
const own = globalThis.crypto;

/** Opens as the helper does, with the library's own key schedule: nothing of what is tested here. */
async function open(sealed: string, body = vectors.request): Promise<Uint8Array> {
  vi.stubGlobal("crypto", own);
  const suite = new CipherSuite({ kem: new XWing(), kdf: new HkdfSha256(), aead: new Chacha20Poly1305() });
  const recipientKey = await suite.kem.deserializePrivateKey(hexToBytes(vectors.recipient_seed_hex));
  const info = concatBytes(utf8("cadenza key answer v1\n"), sha256(utf8(body)));
  const all = fromBase64(sealed)!;
  return new Uint8Array(await suite.open({ recipientKey, info, enc: all.slice(0, 1120) }, all.slice(1120)));
}

function valueIn(plain: Uint8Array): string {
  const size = (plain[0]! << 8) | plain[1]!;
  expect([plain.length, plain.subarray(2 + size).some((b) => b !== 0)]).toEqual([1024, false]);
  return new TextDecoder().decode(plain.subarray(2, 2 + size));
}

afterEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

it("is the whole of what the screens are handed", () => {
  expect(keyCrypto).toEqual({ checkRequest, checkPair, sealAnswer });
});

describe.each([
  [
    "on a phone, which has random bytes and no other crypto",
    { getRandomValues: (into: Uint8Array<ArrayBuffer>) => own.getRandomValues(into) },
  ],
  ["in a browser", own],
])("sealing %s", (_where, crypto) => {
  beforeEach(() => vi.stubGlobal("crypto", crypto));

  it("gives the helper the value and nothing else, in as many bytes as always", async () => {
    for (const value of ["a", vectors.value, "k".repeat(512), "clé 🔑", "é".repeat(256)]) {
      vi.stubGlobal("crypto", crypto);
      const sealed = await sealAnswer(vectors.request, [value]);
      expect([sealed.length, fromBase64(sealed)?.length]).toEqual([2880, 2160]);
      expect(valueIn(await open(sealed))).toBe(value);
    }
  });

  it("is another answer each time", async () => {
    const [a, b] = [await sealAnswer(vectors.request, ["a"]), await sealAnswer(vectors.request, ["a"])];
    expect(a.slice(0, 40)).not.toBe(b.slice(0, 40));
  });

  it("opens for this request only, and not with a bit changed", async () => {
    const sealed = await sealAnswer(vectors.request, [vectors.value]);
    await expect(open(sealed, vectors.request.replace("kr_abc", "kr_abd"))).rejects.toThrow();
    for (const at of [0, 1500, 2879]) {
      const flipped = sealed.slice(0, at) + (sealed[at] === "A" ? "Q" : "A") + sealed.slice(at + 1);
      await expect(open(flipped)).rejects.toThrow();
    }
  });
});

it("opens what the helper's side sealed", async () => {
  for (const sealed of [vectors.sealed_by_go, vectors.sealed_again_by_go]) expect(valueIn(await open(sealed))).toBe(vectors.value);
});

describe("what is not sealed", () => {
  it("no value, two, an empty or too long one, a letter that ends a header, and half a letter", async () => {
    const bad = [
      [],
      [""],
      ["a", "b"],
      ["k".repeat(513)],
      ["é".repeat(257)],
      ["a\nb"],
      ["a\u001f"],
      ["\u0000"],
      ["a\ud800"],
      [5],
      [undefined],
    ];
    for (const values of bad) await expect(sealAnswer(vectors.request, values as string[]), JSON.stringify(values)).rejects.toThrow();
  });

  it("anything for a request that is refused", async () => {
    for (const { Case, Body, Want } of [...vectors.refused, ...vectors.refused_by_ts]) {
      if (Want !== "ok") await expect(sealAnswer(Body, ["a"]), Case).rejects.toThrow("nothing can be sealed");
    }
  });
});

describe("what stays behind", () => {
  /** The bytes this device made of the value, and the plain text handed to the library. */
  function watch() {
    const made: Uint8Array[] = [];
    const { encode } = TextEncoder.prototype;
    vi.spyOn(TextEncoder.prototype, "encode").mockImplementation(function (this: TextEncoder, text) {
      const bytes = encode.call(this, text);
      if (text === vectors.value) made.push(bytes);
      return bytes;
    });
    const seal = vi.spyOn(CipherSuite.prototype, "seal");
    return { made, seal, plain: () => seal.mock.calls[0]![1] as Uint8Array };
  }

  it("is wiped once it is sealed", async () => {
    const { made, plain } = watch();
    await sealAnswer(vectors.request, [vectors.value]);
    expect(made).toHaveLength(1);
    expect([made[0]!.length, plain().length]).toEqual([vectors.value.length, 1024]);
    expect([...made[0]!, ...plain()].every((b) => b === 0)).toBe(true);
  });

  it("is wiped when sealing fails, and the error doesn't repeat it", async () => {
    const { made, seal, plain } = watch();
    seal.mockRejectedValue(new Error(`cannot seal ${vectors.value}`));
    const error = await sealAnswer(vectors.request, [vectors.value]).catch((e: unknown) => e as Error);
    expect(error).toEqual(new Error("the key could not be sealed"));
    expect((error as Error).cause).toBeUndefined();
    expect([...made[0]!, ...plain()].every((b) => b === 0)).toBe(true);
  });

  it("is never sent in another size", async () => {
    vi.spyOn(CipherSuite.prototype, "seal").mockResolvedValue({ enc: new ArrayBuffer(1120), ct: new ArrayBuffer(1041) });
    await expect(sealAnswer(vectors.request, ["a"])).rejects.toThrow("could not be sealed");
  });
});
