import { describe, expect, it } from "vitest";
import cases from "../../../../../internal/pkg/searchtext/testdata/words.json";
import { hasWord, indexWords, queryWords, searchName } from "./searchWords.ts";

const FORMS = ["NFC", "NFD"];

describe("the server's search cases", () => {
  it.each(Object.entries(cases.index))("indexes %j", (text, want) => {
    for (const form of FORMS) expect(indexWords(text.normalize(form)).join(" ")).toBe(want.normalize("NFC"));
  });
  it.each(Object.entries(cases.name))("names %j", (text, want) => {
    for (const form of FORMS) expect(searchName(text.normalize(form))).toBe(want.normalize("NFC"));
  });
});

describe("queryWords", () => {
  it("keeps accents, each word once, and at most 8 words", () => {
    expect(queryWords("Kế hoạch KẾ".normalize("NFD"))).toEqual(["kế", "hoạch"].map((w) => w.normalize("NFC")));
    expect(queryWords("a b c d e f g h i")).toHaveLength(8);
  });
  it("cuts a long word where the index does", () => {
    expect(queryWords("é".repeat(70))).toEqual(["é".repeat(64)]);
    expect(indexWords("é".repeat(70))).toEqual(["é".repeat(64), "e".repeat(64)]);
  });
});

it("matches either Vietnamese tone position in saved titles", () => {
  for (const [a, b] of [
    ["HÒA", "hoà"],
    ["thủy", "thuỷ"],
    ["khỏe", "khoẻ"],
    ["ủy", "uỷ"],
  ] as const) {
    expect(hasWord(indexWords(a), b.normalize("NFD"))).toBe(true);
    expect(hasWord(indexWords(b), a)).toBe(true);
  }
  expect(hasWord(indexWords("hóa"), "hoà")).toBe(false);
  expect(hasWord(indexWords("poésie"), "póe")).toBe(false);
});
