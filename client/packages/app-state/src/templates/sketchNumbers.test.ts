import { expect, it } from "vitest";
import { exactNumber } from "@cadenza/app-transport";
import { chartShape } from "./sketchText.ts";

it("the small chart takes a number with many digits for the amount it is", () => {
  const shape = (n: unknown) => chartShape({ data: { values: [{ n }, { n: 5e18 }] }, encoding: { y: { field: "n" } } });
  expect(shape(exactNumber("10000000000000000001"))).toEqual(shape(1e19));
});
