import { expect, it } from "vitest";
import { toBase64, utf8 } from "../text.ts";
import vectors from "../testdata/vectors.json";
import { formsIn, keyIn, openSealed } from "./helper.ts";

const KEY = "key_made_up_for_this_test";
const padded = (before: number, text = KEY) => {
  const plain = new Uint8Array(2160);
  plain.set(utf8(text), before);
  return toBase64(plain);
};
const inBody = (sealed: string) => JSON.stringify([{ sealed, duration: 3600 }]);

it("opens what was sealed for the example's request", async () => {
  expect(keyIn(await openSealed(vectors.sealed_by_go))).toBe(vectors.value);
  expect(formsIn(inBody(vectors.sealed_by_go), vectors.value)).toEqual([]);
});

it("finds a key that is only written another way, wherever it begins", () => {
  const backwards = [...KEY].reverse().join("");
  const hex = Array.from(utf8(KEY), (b) => b.toString(16)).join("");
  for (const sent of [KEY, padded(0), padded(1), padded(2)]) expect(formsIn(inBody(sent), KEY)).toContain("plain");
  for (const sent of [backwards, padded(1, backwards)]) expect(formsIn(inBody(sent), KEY)).toContain("reversed");
  for (const sent of [hex, hex.toUpperCase(), padded(2, hex)]) expect(formsIn(inBody(sent), KEY)).toContain("plain, hex");
  expect(formsIn(inBody(padded(2, toBase64(utf8(KEY)))), KEY)).toEqual(["plain, base64"]);
});

it("finds the fill marker as a URL component or standard base64", () => {
  const marker = vectors.fill.values[1]!;
  const standard = btoa(String.fromCharCode(...utf8(marker)));
  expect(formsIn(encodeURIComponent(marker), marker)).toContain("plain, URL");
  expect(formsIn(standard, marker)).toContain("plain, base64");
});
