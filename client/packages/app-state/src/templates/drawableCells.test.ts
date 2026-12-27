import { expect, it } from "vitest";
import { cellsProblem } from "./cells.ts";
import { drawableCells } from "./drawableCells.ts";

it("calls a column without a name by its number", () => {
  const grid = [
    ["City", "", ""],
    ["Huế", "120", ""],
  ];
  expect(drawableCells({ grid }).grid).toEqual([
    ["City", "Column 2"],
    ["Huế", "120"],
  ]);
});
it("leaves out of a chart what is no number", () => {
  const cells = {
    mark: "bar",
    grid: [
      ["", "Sales"],
      ["May", "many"],
      ["June", "1,200.5"],
    ],
  };
  expect(drawableCells(cells).grid).toEqual([
    ["", "Sales"],
    ["May", null],
    ["June", "1,200.5"],
  ]);
  expect(cellsProblem(drawableCells(cells))).toBeUndefined();
});
