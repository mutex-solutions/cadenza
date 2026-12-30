import { CipherSuite } from "@hpke/core";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { keyCrypto } from "./seal.ts";
import { keyIn, openSealed, valuesIn } from "./test/helper.ts";
import { fromBase64 } from "./text.ts";
import vectors from "./testdata/vectors.json";
import { checkPair, checkRequest } from "./wire.ts";

const { sealAnswer } = keyCrypto;
const own = globalThis.crypto;

/** Opens as the helper does, on its own computer. */
async function open(sealed: string, body = vectors.request): Promise<Uint8Array> {
  vi.stubGlobal("crypto", own);
  return openSealed(sealed, body);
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
    for (const value of ["abcd", vectors.value, "k".repeat(4096), "clé 🔑", "é".repeat(256)]) {
      vi.stubGlobal("crypto", crypto);
      const sealed = await sealAnswer(vectors.request, [value], 900);
      expect([sealed.length, fromBase64(sealed)?.length]).toEqual([45239, 33929]);
      expect(valuesIn(await open(sealed), vectors.request, 900)).toEqual([value]);
    }
  });

  it("is another answer each time", async () => {
    const [a, b] = [await sealAnswer(vectors.request, ["abcd"], 900), await sealAnswer(vectors.request, ["abcd"], 900)];
    expect(a.slice(0, 40)).not.toBe(b.slice(0, 40));
  });

  it("opens for this request only, and not with a bit changed", async () => {
    const sealed = await sealAnswer(vectors.request, [vectors.value], 900);
    await expect(open(sealed, vectors.request.replace("kr_abc", "kr_abd"))).rejects.toThrow();
    for (const at of [0, 1500, 2879]) {
      const flipped = sealed.slice(0, at) + (sealed[at] === "A" ? "Q" : "A") + sealed.slice(at + 1);
      await expect(open(flipped)).rejects.toThrow();
    }
  });
});

it("opens what the helper's side sealed", async () => {
  for (const sealed of [vectors.sealed_by_go]) expect(keyIn(await open(sealed))).toBe(vectors.value);
});

describe("what is not sealed", () => {
  it("no value, two, an empty or too long one, a letter that ends a header, and half a letter", async () => {
    const bad = [
      [],
      [""],
      ["abc"],
      ["éé"],
      ["four\u2028lines"],
      ["abcd\x7f"],
      ["abcd\u0085"],
      ["a", "b"],
      ["k".repeat(4097)],
      ["é".repeat(2049)],
      ["a\nb"],
      ["a\u001f"],
      ["\u0000"],
      ["a\ud800"],
      [5],
      [undefined],
    ];
    for (const values of bad) await expect(sealAnswer(vectors.request, values as string[], 900), JSON.stringify(values)).rejects.toThrow();
  });

  it("anything for a request that is refused", async () => {
    for (const { Case, Body, Want } of [...vectors.invalid.map((Body) => ({ Case: "invalid", Body, Want: "malformed" }))]) {
      if (Want !== "ok") await expect(sealAnswer(Body, ["abcd"], 900), Case).rejects.toThrow("nothing can be sealed");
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
    await sealAnswer(vectors.request, [vectors.value], 900);
    expect(made).toHaveLength(1);
    expect([made[0]!.length, plain().length]).toEqual([vectors.value.length, 32793]);
    expect([...made[0]!, ...plain()].every((b) => b === 0)).toBe(true);
  });

  it("is wiped when sealing fails, and the error doesn't repeat it", async () => {
    const { made, seal, plain } = watch();
    seal.mockRejectedValue(new Error(`cannot seal ${vectors.value}`));
    const error = await sealAnswer(vectors.request, [vectors.value], 900).catch((e: unknown) => e as Error);
    expect(error).toEqual(new Error("the key could not be sealed"));
    expect((error as Error).cause).toBeUndefined();
    expect([...made[0]!, ...plain()].every((b) => b === 0)).toBe(true);
  });

  it("is never sent in another size", async () => {
    vi.spyOn(CipherSuite.prototype, "seal").mockResolvedValue({ enc: new ArrayBuffer(1120), ct: new ArrayBuffer(1041) });
    await expect(sealAnswer(vectors.request, ["abcd"], 900)).rejects.toThrow("could not be sealed");
  });
});

it("binds duration in the padded bytes and refuses timed use", async () => {
  const body = vectors.request;
  const plain = await open(await sealAnswer(body, [vectors.value], 900));
  expect(new DataView(plain.buffer, plain.byteOffset).getUint32(0)).toBe(900);
  await expect(sealAnswer(body.replace('"duration":900', '"duration":0'), [vectors.value], 900)).rejects.toThrow();
});

it("seals when the person answered, for the computer counts from there", async () => {
  vi.spyOn(Date, "now").mockReturnValue(1_798_387_210_999);
  const plain = await open(await sealAnswer(vectors.request, [vectors.value], 900));
  expect(new DataView(plain.buffer, plain.byteOffset).getUint32(4)).toBe(1_798_387_210);
});

it("checks the requested duration before reading a field", async () => {
  const read = vi.fn(() => "");
  const values = Object.defineProperty([""], "0", { get: read });
  await expect(sealAnswer(vectors.request, values, 3600)).rejects.toThrow("nothing can be sealed");
  expect(read).not.toHaveBeenCalled();
});
