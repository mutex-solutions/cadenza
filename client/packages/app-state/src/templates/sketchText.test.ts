import { expect, it } from "vitest";
import { chartShape } from "./sketchText.ts";

it("uses the sample outline for non-scalar chart fields and points", () => {
  const object = { toString: "label" };
  const sample = chartShape({});
  expect(chartShape({ encoding: { y: { field: object } } })).toEqual(sample);
  expect(chartShape({ mark: { type: object } })).toEqual(sample);
  expect(chartShape({ encoding: { y: { field: "a" } }, data: { values: [{ a: object }] } })).toEqual(sample);
  expect(chartShape({ data: { values: [[object]] } })).toEqual(sample);
  expect(chartShape({ mark: "line", data: { values: ["2", 4] } })).toEqual({ line: true, points: [0.04, 1] });
});
