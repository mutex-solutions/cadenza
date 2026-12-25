import { describe, expect, it } from "vitest";
import { type TextChange, changesBetween } from "./version.ts";

function apply(text: string, changes: readonly TextChange[]): string {
  let out = "";
  let at = 0;
  for (const c of changes) {
    expect(c.from, "changes are in order and apart").toBeGreaterThanOrEqual(at);
    out += text.slice(at, c.from) + c.insert;
    at = c.to;
  }
  return out + text.slice(at);
}

/** A repeatable stream of numbers, so a failing case can be run again. */
function numbers(seed: number): (below: number) => number {
  let s = seed;
  return (below) => {
    s = (s * 1103515245 + 12345) % 2147483648;
    return s % below;
  };
}

const WORDS = ["", "a", "b", "- [ ] việc", "## Phần", "x\r", "👩‍👧 emoji", "  ", "| a | b |", "one hai ba", "one HAI ba bốn", "漢字 かな"];

describe("the changes between two versions of a note", () => {
  it("are none when nothing changed", () => {
    expect(changesBetween("same\ntext", "same\ntext")).toEqual([]);
  });

  it("touch only the lines that differ", () => {
    const text = "one\ntwo\nthree\nfour\nfive";
    expect(changesBetween(text, "one\nTWO\nthree\nfour\nfive!")).toEqual([
      { from: 4, to: 7, insert: "TWO" },
      { from: 23, to: 23, insert: "!" },
    ]);
  });

  it("put a new line in front of the line it comes before, and say that it pushes that line down", () => {
    expect(changesBetween("one\nthree", "one\ntwo\nthree")).toEqual([{ from: 4, to: 4, insert: "two\n", pushes: true }]);
    expect(changesBetween("one", "one\ntwo")).toEqual([{ from: 3, to: 3, insert: "\ntwo" }]);
    expect(changesBetween("one\n", "one\n\ntwo")).toEqual([{ from: 4, to: 4, insert: "\ntwo" }]);
  });

  it("take whole lines out with their line end", () => {
    expect(changesBetween("one\ntwo\nthree", "one\nthree")).toEqual([{ from: 4, to: 8, insert: "" }]);
    expect(changesBetween("one\ntwo\nthree", "one\ntwo")).toEqual([{ from: 7, to: 13, insert: "" }]);
    expect(changesBetween("one\ntwo", "")).toEqual([{ from: 0, to: 7, insert: "" }]);
  });

  it("keep the part of a changed line that stayed, and never cut a character in two", () => {
    expect(changesBetween("say hello there", "say goodbye there")).toEqual([{ from: 4, to: 9, insert: "goodbye" }]);
    const changes = changesBetween("a 😀 b", "a 😁 b");
    expect(changes).toEqual([{ from: 2, to: 4, insert: "😁" }]);
  });

  it("leave the words between two changes in one line alone", () => {
    expect(changesBetween("left mine right", "LEFT mine RIGHT")).toEqual([
      { from: 0, to: 4, insert: "LEFT" },
      { from: 10, to: 15, insert: "RIGHT" },
    ]);
    expect(changesBetween("我的笔记很长", "你的笔记不长")).toEqual([
      { from: 0, to: 1, insert: "你" },
      { from: 4, to: 5, insert: "不" },
    ]);
  });

  it("keep a Windows line end as part of its line", () => {
    const text = "one\r\ntwo\r\n";
    const next = "one\r\nzwei\r\n";
    expect(apply(text, changesBetween(text, next))).toBe(next);
    expect(changesBetween(text, next)).toEqual([{ from: 5, to: 8, insert: "zwei" }]);
  });

  it("turn any text into any other, exactly", () => {
    const next = numbers(7);
    for (let round = 0; round < 400; round++) {
      const lines = (count: number) => Array.from({ length: count }, () => WORDS[next(WORDS.length)] ?? "").join("\n");
      const from = lines(next(12));
      const to = next(4) === 0 ? lines(next(12)) : edited(from, next);
      expect(apply(from, changesBetween(from, to)), `round ${round}`).toBe(to);
    }
  });

  it("still gives the right text when more lines changed than it searches through", () => {
    const from = Array.from({ length: 1500 }, (_, i) => `old ${i}`).join("\n");
    const to = `first\n${Array.from({ length: 1500 }, (_, i) => `new ${i}`).join("\n")}\nlast`;
    const changes = changesBetween(`same\n${from}\nsame`, `same\n${to}\nsame`);
    expect(changes).toHaveLength(1);
    expect(apply(`same\n${from}\nsame`, changes)).toBe(`same\n${to}\nsame`);
  });
});

/** A few lines changed, added or removed, as another writer would. */
function edited(text: string, next: (below: number) => number): string {
  const lines = text.split("\n");
  for (let n = next(4) + 1; n > 0; n--) {
    const at = next(lines.length + 1);
    const kind = next(3);
    if (kind === 0) lines.splice(at, 0, WORDS[next(WORDS.length)] ?? "");
    else if (kind === 1) lines.splice(at, 1);
    else lines.splice(at, 1, `${lines[at] ?? ""}${WORDS[next(WORDS.length)] ?? ""}`);
  }
  return lines.join("\n");
}
