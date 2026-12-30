import { expect, it } from "vitest";
import { drawingJoins } from "./drawingJoins.ts";

const box = (id: string, text?: string, type = "rectangle") => [
  { id, type },
  ...(text ? [{ id: `${id}-t`, type: "text", containerId: id, text }] : []),
];
const arrow = (from: string, to: string, more = {}) => ({
  id: `${from}-${to}`,
  type: "arrow",
  startBinding: { elementId: from },
  endBinding: { elementId: to },
  startArrowhead: null,
  endArrowhead: "arrow",
  ...more,
});
const joins = (...elements: object[]) => drawingJoins({ type: "excalidraw", elements });
const two = [...box("a", "Checkout"), ...box("b", "Card\n payment")];

it("says what each arrow joins, in its direction and with its words", () => {
  expect(joins(...two, arrow("a", "b"))).toBe("Checkout to Card payment");
  expect(joins(...two, arrow("a", "b"), ...box("a-b", "pays").slice(1))).toBe("Checkout to Card payment (pays)");
  expect(joins(...two, arrow("a", "b", { startArrowhead: "arrow", endArrowhead: null }))).toBe("Card payment to Checkout");
  expect(joins(...two, arrow("a", "b", { startArrowhead: "arrow" }))).toBe("Checkout and Card payment");
  expect(joins(...two, arrow("a", "b", { type: "line", endArrowhead: null }))).toBe("Checkout and Card payment");
  expect(joins(...two, arrow("a", "b"), arrow("b", "a"))).toBe("Checkout to Card payment; Card payment to Checkout");
});

it("says the shape where it has no words, and nothing of two such shapes", () => {
  const some = [...two, ...box("c", undefined, "diamond"), ...box("d", undefined, "ellipse")];
  expect(joins(...some, arrow("a", "c"), arrow("c", "d"))).toBe("Checkout to a diamond");
});

it("says nothing of an arrow with a loose end, one to a shape that is gone, or a file it can't read", () => {
  expect(joins(...two, arrow("a", "b", { endBinding: null }), arrow("a", "gone"), arrow("b", "a", { isDeleted: true }))).toBe("");
  expect(joins({ ...two[0], isDeleted: true }, ...two.slice(1), arrow("a", "b"))).toBe("");
  for (const scene of [null, [], "x", { elements: 5 }, { elements: [null, 3, "x", { type: "arrow" }] }])
    expect(drawingJoins(scene)).toBe("");
});

it("ends a long list with how many more there are", () => {
  const said = joins(...two, ...Array.from({ length: 53 }, () => arrow("a", "b")));
  expect(said.split("; ")).toHaveLength(51);
  expect(said).toMatch(/; and 3 more$/);
});
