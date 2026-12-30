import { afterEach, expect, it, vi } from "vitest";
import { keyCrypto } from "./seal.ts";
import { fromBase64 } from "./text.ts";
import vectors from "./testdata/vectors.json";

// A file of its own: the library remembers the first source of random bytes it finds.
const seal = () => keyCrypto.sealAnswer(vectors.request, ["abcd"], 900);

afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

it("takes its randomness from the device, and gives no answer without it", async () => {
  // An answer says in which second it was given: both have to be from the same one.
  vi.useFakeTimers({ toFake: ["Date"], now: 1_800_000_000_000 });
  const asked: number[] = [];
  let next = 7;
  vi.stubGlobal("crypto", {
    getRandomValues(into: Uint8Array) {
      asked.push(into.length);
      return into.fill(next);
    },
  });
  const first = await seal();
  expect(await seal()).toBe(first);
  expect(asked).toEqual([32, 32, 32, 32]); // one for each half of the key exchange, twice
  vi.setSystemTime(1_800_000_001_000);
  expect(await seal()).not.toBe(first);
  next = 8;
  const [a, b] = [fromBase64(first)!, fromBase64(await seal())!];
  expect([a.subarray(0, 32), a.subarray(1088, 1120)]).not.toEqual([b.subarray(0, 32), b.subarray(1088, 1120)]);

  const broken = () => {
    throw new Error("no luck");
  };
  for (const crypto of [{}, { getRandomValues: broken }]) {
    vi.stubGlobal("crypto", crypto);
    await expect(seal()).rejects.toThrow("the key could not be sealed");
  }
});
