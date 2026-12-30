import { expect, it } from "vitest";
import { Box, Picture } from "./widgets.ts";

it("a tick box is drawn anew only when something of it changed", () => {
  const box = new Box(false, "Pack", false);
  expect(box.eq(new Box(false, "Pack", false))).toBe(true);
  expect(box.eq(new Box(true, "Pack", false))).toBe(false);
  expect(box.eq(new Box(false, "Unpack", false))).toBe(false);
  expect(box.eq(new Box(false, "Pack", true))).toBe(false);
});

it("pictures with the same alt text but different sources compare unequal", () => {
  const picture = new Picture("first.png", "Map");
  expect(picture.eq(new Picture("second.png", "Map"))).toBe(false);
});
