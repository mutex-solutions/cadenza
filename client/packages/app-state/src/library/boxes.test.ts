import { describe, expect, it } from "vitest";
import { boxPart, waitingWords } from "./boxes.ts";

describe("the words of a heading", () => {
  it.each([
    [{ total: 12, unread: 3, needsYou: 2 }, "12 artifacts · 3 unread", "2 need you"],
    [{ total: 1, unread: 1, needsYou: 1 }, "1 artifact · 1 unread", "1 needs you"],
    [{ total: 4, unread: 0, needsYou: 0 }, "4 artifacts", ""],
  ])("%o", (waits, text, need) => {
    expect(waitingWords(waits)).toEqual({ text, need });
  });

  it("leaves the total out where the line counts something else", () => {
    expect(waitingWords({ total: 9, unread: 3, needsYou: 0 }, false).text).toBe("3 unread");
  });
});

describe("the part of a box that shows", () => {
  const rows = (n: number) => Array.from({ length: n }, (_, i) => i);
  it.each([
    ["five or fewer need no button", { n: 5 }, [5, 0, false]],
    ["five, then the rest", { n: 7 }, [5, 2, false]],
    ["rows not loaded yet count", { n: 3, total: 12 }, [3, 5, false]],
    ["opened", { n: 12, opened: 10 }, [10, 2, true]],
    ["folded", { n: 12, opened: 0 }, [0, 5, false]],
  ] as [string, { n: number; opened?: number; total?: number }, unknown[]][])("%s", (_name, box, want) => {
    const part = boxPart(rows(box.n), box.opened, box.total);
    expect([part.shown.length, part.more, part.fewer]).toEqual(want);
  });
});
