import { describe, expect, it } from "vitest";
import cases from "../../../../internal/kernel/testdata/letters.json";
import { clipChars, clipTitle, seenLetters } from "./letters.ts";
import { shortened, titleFits } from "./titleWords.ts";

const FAMILY = "👨\u200d👩\u200d👧\u200d👦";
const chars = (text: string) => Array.from(text).length;

describe("the server's cases", () => {
  it.each(cases)("$why", ({ text, letters }) => {
    expect(seenLetters(text)).toEqual(letters);
  });
  it.each(cases)("$why, cut", ({ text, letters }) => {
    const whole = letters.map((_, i) => letters.slice(0, i + 1).join(""));
    for (let limit = 1; limit <= text.length + 1; limit++) {
      const cut = clipChars(text, limit);
      expect(chars(cut)).toBeLessThanOrEqual(limit);
      expect(["", ...whole].includes(cut) || letters[0]?.startsWith(cut)).toBe(true);
    }
  });
});

it("counts and cuts titles as the server does", () => {
  for (const title of [FAMILY.repeat(29), "🇻🇳".repeat(200), "a".repeat(200), "🎹".repeat(200)]) {
    expect(titleFits(title, 200)).toBe(true);
    expect(clipTitle(title, 200)).toBe(title);
  }
  for (const title of ["🇻🇳".repeat(201), "a".repeat(201), `a${"\u0301".repeat(2000)}`]) {
    expect(titleFits(title, 200)).toBe(false);
    expect(titleFits(clipTitle(title, 200), 200)).toBe(true);
  }
  expect(clipTitle("a".repeat(199) + FAMILY + "b", 200)).toBe("a".repeat(199) + FAMILY);
});

it("shortens by the characters people see", () => {
  expect(shortened("🇻🇳".repeat(5), 5)).toBe("🇻🇳".repeat(5));
  expect(shortened("🇻🇳".repeat(6), 5)).toBe(`${"🇻🇳".repeat(5)}…`);
  expect(shortened("one two", 4)).toBe("one…");
});

it("reads a long text once, whatever it is made of", () => {
  const start = performance.now();
  for (const sign of ["\u0301", "\u200d", "\u094d", "\u1100", "👨\u200d", "क\u094d", "🇻"])
    expect(seenLetters(`a${sign.repeat(1e5)}`).length).toBeGreaterThan(0);
  expect(performance.now() - start).toBeLessThan(5000);
});
