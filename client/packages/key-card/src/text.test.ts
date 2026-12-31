import { describe, expect, it } from "vitest";
import { showsLetter } from "@cadenza/app-transport/keyText";
import vectors from "./testdata/vectors.json";
import { fromBase64, isBroken, isPlain, isReadable, toBase64, utf8 } from "./text.ts";

describe("the text of a message", () => {
  it("refuses the first and last letter of every shared range, and checks their neighbours against the allowed categories", () => {
    const ranges = vectors.refused_text_ranges_hex as [number, number][];
    expect(ranges).toHaveLength(12);
    const isRefused = (c: number) => ranges.some(([first, last]) => c >= first && c <= last);
    for (const [first, last] of ranges) {
      for (const c of [first - 1, first, last, last + 1]) {
        if (c < 0 || c > 0x10ffff || (c >= 0xd800 && c <= 0xdfff)) continue;
        expect([c.toString(16), isReadable(`a${String.fromCodePoint(c)}`, 200)]).toEqual([
          c.toString(16),
          !isRefused(c) &&
            !vectors.agent_text.blank.includes(String.fromCodePoint(c)) &&
            /[ \p{L}\p{Nd}\p{M}\p{P}\p{S}]/u.test(String.fromCodePoint(c)),
        ]);
      }
    }
  });

  it("refuses half a letter, and takes a whole one outside the first plane", () => {
    for (const half of ["\ud800", "\udfff", "a\ud83d", "\udd11\ud83d"])
      expect([isReadable(half, 200), isBroken(half)]).toEqual([false, true]);
    expect([isReadable("🔑", 200), isBroken("🔑")]).toEqual([true, false]);
  });

  it("finds no letter that shows in what the table calls blank, and one beside it", () => {
    for (const blank of vectors.agent_text.blank)
      expect([blank, showsLetter(blank), showsLetter(`${blank}a`)]).toEqual([blank, false, true]);
    for (const text of ["🔑", "❤️", "é", "ก็", "“"]) expect([text, showsLetter(text)]).toEqual([text, true]);
  });

  it("counts bytes, not letters", () => {
    expect([isReadable("é".repeat(100), 200), isReadable("é".repeat(101), 200), isReadable("a".repeat(5000), 200)]).toEqual([
      true,
      false,
      false,
    ]);
  });

  it("knows what a program may write", () => {
    expect([isPlain(" ~"), isPlain(""), isPlain("a\n"), isPlain("a\u007f"), isPlain("é"), isPlain("\u001f")]).toEqual([
      true,
      true,
      false,
      false,
      false,
      false,
    ]);
  });
});

describe("base64", () => {
  it("gives back every byte", () => {
    const all = Uint8Array.from({ length: 256 }, (_, i) => i);
    expect(fromBase64(toBase64(all))).toEqual(all);
    expect(toBase64(Uint8Array.of(0xfb, 0xff))).toBe("-_8");
    expect(utf8("é")).toEqual(Uint8Array.of(0xc3, 0xa9));
  });

  it("reads one spelling only", () => {
    expect(fromBase64("-_8")).toEqual(Uint8Array.of(0xfb, 0xff));
    for (const other of ["+/8", "-_8=", "-_9", "-_ 8", "-_\n8", "-", "é", "-_8\u0000"]) expect(fromBase64(other)).toBeUndefined();
    expect(fromBase64(undefined as unknown as string)).toBeUndefined();
  });
});
