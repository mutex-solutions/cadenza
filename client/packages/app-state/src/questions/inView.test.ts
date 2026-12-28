import { describe, expect, it } from "vitest";
import { followQuestions, stepTo, type SeenCard } from "./inView.ts";
import type { Asked } from "./order.ts";

const HEIGHT = 900;
const LINE = 300;
/** Cards of a page, given from its top, as they are seen with it scrolled to y. */
const seenAt = (cards: [string, number, number][], y: number): SeenCard[] =>
  cards.map(([id, top, bottom]) => ({ id, top: top - y, bottom: bottom - y }));
/** Six questions, each after a long part. */
const FAR = Array.from({ length: 6 }, (_, i): [string, number, number] => [`q${i + 1}`, 1000 * (i + 1), 1000 * (i + 1) + 300]);
const CLOSE: [string, number, number][] = [
  ["a", 1000, 1200],
  ["b", 1214, 1414],
];
const follow = (was?: string) => {
  const f = followQuestions(was);
  return {
    goTo: f.goTo,
    touched: f.touched,
    at: (cards: [string, number, number][], y: number) => f.look(seenAt(cards, y), { height: HEIGHT, line: LINE }),
  };
};

describe("the question the bar names while you scroll", () => {
  it("is each one as it comes on screen, down to the sixth and back", () => {
    const f = follow();
    f.goTo("q1");
    f.at(FAR, 800);
    expect([1800, 2800, 3800, 4800, 5800].map((y) => f.at(FAR, y))).toEqual(["q2", "q3", "q4", "q5", "q6"]);
    expect(f.at(FAR, 2800)).toBe("q3");
  });

  it("stays the last one while none is on screen, and one that only shows its edge doesn't count", () => {
    const f = follow();
    const apart: [string, number, number][] = [
      ["a", 1000, 1300],
      ["b", 4000, 4300],
    ];
    expect(f.at(apart, 0)).toBeUndefined();
    expect(f.at(apart, 150)).toBeUndefined();
    expect(f.at(apart, 800)).toBe("a");
    expect(f.at(apart, 2000)).toBe("a");
    expect(f.at(apart, 3150)).toBe("a");
    expect(f.at(apart, 3200)).toBe("b");
  });

  it("changes once between two close together, however the page trembles there", () => {
    const f = follow();
    const named: (string | undefined)[] = [];
    for (let y = 800; y <= 1100; y++) for (const shake of [0, 6, -6]) named.push(f.at(CLOSE, y + shake));
    expect(named.filter((id, i) => id !== named[i - 1])).toEqual(["a", "b"]);
  });

  it("stays the one you went to until you scroll well away from it", () => {
    const f = follow();
    // At the top of the screen, with the next one at the line you read at.
    f.goTo("a");
    expect(f.at(CLOSE, 988)).toBe("a");
    expect(f.at(CLOSE, 1050)).toBe("a");
    expect(f.at(CLOSE, 1213)).toBe("b");
    expect(f.at(CLOSE, 1200)).toBe("b");
  });

  it("is the one you were at when you come back, until you scroll on yourself", () => {
    const f = follow("a");
    // Drawn from its top first, then brought back to the place.
    expect(f.at(CLOSE, 0)).toBeUndefined();
    expect(f.at(CLOSE, 700)).toBe("a");
    expect(f.at(CLOSE, 988)).toBe("a");
    f.touched();
    expect(f.at(CLOSE, 1000)).toBe("a");
    expect(f.at(CLOSE, 1213)).toBe("b");
    // One you left behind by scrolling isn't named when another is on screen.
    expect(follow("q1").at(FAR, 3800)).toBe("q4");
  });

  it("stays the one you went to while its page is still opening", () => {
    const f = follow();
    f.at(CLOSE, 900);
    f.goTo("elsewhere");
    expect(f.at(CLOSE, 900)).toBe("elsewhere");
    expect(f.at([["elsewhere", 1000, 1300]], 988)).toBe("elsewhere");
  });

  it("lets go of the one you went to when it left the page and you move on", () => {
    const f = follow();
    f.goTo("a");
    expect(f.at(CLOSE, 988)).toBe("a");
    // You turned the page, or its agent took the question back.
    const next: [string, number, number][] = [["c", 1000, 1300]];
    f.touched();
    expect(f.at([], 0)).toBe("a");
    expect(f.at(next, 988)).toBe("c");
    // The same for one whose page never showed.
    f.goTo("elsewhere");
    expect(f.at(next, 988)).toBe("elsewhere");
    f.touched();
    expect(f.at(next, 988)).toBe("c");
  });
});

describe("where an arrow goes", () => {
  const asked = (states: Record<string, Asked["state"]>) => Object.entries(states).map(([id, state]) => ({ q: { id }, state }) as Asked);

  it.each(["skipped", "answered", "waiting", "withdrawn"] as const)(
    "doesn't pass the question the page moved to once yours is %s",
    (done) => {
      const list = asked({ a: done, b: "open", c: "open" });
      expect(stepTo(list, "a", "b", 1)).toBe("b");
      expect(stepTo(list, "b", "b", 1)).toBe("c");
      expect(stepTo(list, "a", "a", 1)).toBe("b");
      expect(stepTo(list, "a", "b", -1)).toBe("c");
    },
  );

  it("goes on from the one you scrolled to while yours is open", () => {
    const list = asked({ a: "open", b: "open", c: "open" });
    expect(stepTo(list, "a", "b", 1)).toBe("c");
    expect(stepTo(list, "a", "c", -1)).toBe("b");
    expect(stepTo(list, undefined, "a", 1)).toBe("a");
    expect(stepTo(list, undefined, "b", 1)).toBe("c");
  });

  it("has nowhere to go when all are done", () => {
    expect(stepTo(asked({ a: "skipped", b: "answered" }), "a", "b", 1)).toBeUndefined();
  });
});
