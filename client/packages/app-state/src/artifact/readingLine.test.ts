import { describe, expect, it } from "vitest";
import { placeAt, placeMoved, readingLine } from "./readingLine.ts";

describe("the line you read at", () => {
  it.each([
    ["at the top of a long page", 0, 5000, 300],
    ["in the middle", 2000, 5000, 300],
    ["300 px before the end", 3800, 5000, 600],
    ["at the end", 4100, 5000, 900],
    ["on a page that fits the window", 0, 700, 900],
  ])("%s", (_, scrolled, page, want) => {
    expect(readingLine({ height: 900, scrolled, page })).toBe(want);
  });
});

describe("the place you read", () => {
  const piece = (top: number, height: number) => {
    const box = { top, height };
    return { box, getBoundingClientRect: () => box };
  };

  it("is a part of the last piece above the line, and moves with it", () => {
    const [one, two, empty, below] = [piece(-500, 600), piece(200, 400), piece(250, 0), piece(700, 100)];
    const place = placeAt([one, two, empty, below], 300)!;
    expect(place).toMatchObject({ piece: two, part: 0.25, y: 300 });
    Object.assign(two.box, { top: 100, height: 200 });
    expect(placeMoved(place)).toBe(-150);
  });

  it("is the end of a piece that stops above the line, and none when all start below it", () => {
    expect(placeAt([piece(0, 100)], 300)).toMatchObject({ part: 1, y: 100 });
    expect(placeAt([piece(301, 100)], 300)).toBeUndefined();
  });
});
