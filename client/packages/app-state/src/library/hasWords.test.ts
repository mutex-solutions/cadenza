import { describe, expect, it } from "vitest";
import { hasWords } from "./hasWords.ts";
import { indexWords } from "./searchWords.ts";

describe("hasWords", () => {
  it("says of every character what the words of the search say", () => {
    const differs: string[] = [];
    // Those it calls nothing are asked for many at once: the words of all of them together are none.
    let nothing: string[] = [];
    const ask = () => {
      if (indexWords(nothing.join(" ")).length) differs.push(...nothing.filter((c) => indexWords(c).length));
      nothing = [];
    };
    for (let c = 0; c <= 0x10ffff; c++) {
      if (c >= 0xd800 && c <= 0xdfff) continue;
      const text = String.fromCodePoint(c);
      if (!hasWords(text)) nothing.push(text);
      else if (!indexWords(text).length) differs.push(text);
      if (nothing.length === 4096) ask();
    }
    ask();
    expect(differs).toEqual([]);
  });

  it.each(["", "???", "  – …", "\ufffd", "\u0301"])("finds nothing in %j", (text) => expect(hasWords(text)).toBe(false));
  it.each(["Plan", "2", "が", "?! 👍", "İ"])("finds something in %j", (text) => expect(hasWords(text)).toBe(true));
});
