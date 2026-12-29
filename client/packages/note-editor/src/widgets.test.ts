import { expect, it } from "vitest";
import { Box } from "./widgets.ts";

it("a tick box is drawn anew only when something of it changed", () => {
  const box = new Box(false, "Pack", false);
  expect(box.eq(new Box(false, "Pack", false))).toBe(true);
  expect(box.eq(new Box(true, "Pack", false))).toBe(false);
  expect(box.eq(new Box(false, "Unpack", false))).toBe(false);
  expect(box.eq(new Box(false, "Pack", true))).toBe(false);
});
