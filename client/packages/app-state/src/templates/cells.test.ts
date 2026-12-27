import { expect, it } from "vitest";
import { cellsData, cellsOf, cellsProblem, emptyCells, noCells, pasteCells, readCells } from "./cells.ts";

it("reads what a spreadsheet copies", () => {
  expect(readCells("A\tB\r\n1\t\r\n")).toEqual([
    ["A", "B"],
    ["1", ""],
  ]);
  expect(readCells('"two\nlines"\t"say ""hi"""\n5" pipe\tx')).toEqual([
    ["two\nlines", 'say "hi"'],
    ['5" pipe', "x"],
  ]);
  expect(readCells("just words, with a comma")).toEqual([["just words, with a comma"]]);
  expect(readCells("")).toEqual([[""]]);
});
it("grows for pasted cells and leaves the others", () => {
  expect(
    pasteCells(
      [
        ["Name", "Sum"],
        ["An", 5],
      ],
      1,
      1,
      [["6", "x"], ["7"]],
    ),
  ).toEqual([
    ["Name", "Sum", ""],
    ["An", "6", "x"],
    ["", "7", ""],
  ]);
});
it("sends a table as it was typed, without the empty end", () => {
  const cells = {
    grid: [
      ["Year", "Sum", ""],
      ["2026", 5, ""],
      ["", "", ""],
    ],
  };
  expect(cellsData(cells)).toEqual({ columns: ["Year", "Sum"], rows: [["2026", 5]] });
  expect(cellsOf("table", cellsData(cells))).toEqual({
    grid: [
      ["Year", "Sum"],
      ["2026", 5],
    ],
  });
  expect(noCells(emptyCells("table"))).toBe(true);
});
it("says what is wrong with cells", () => {
  const rows = (n: number) => ({ grid: [["A"], ...Array.from({ length: n }, () => ["x"])] });
  expect(cellsProblem(rows(500))).toBeUndefined();
  expect(cellsProblem(rows(501))).toBe("Use up to 500 rows. There are 501.");
  expect(cellsProblem(rows(4), 3)).toBe("Use up to 3 rows. There are 4.");
  expect(cellsProblem({ grid: [Array.from({ length: 31 }, () => "c")] })).toBe("Use up to 30 columns. There are 31.");
  expect(
    cellsProblem({
      grid: [
        ["A", ""],
        ["1", "2"],
      ],
    }),
  ).toBe("Name column 2.");
  expect(
    cellsProblem({
      mark: "bar",
      grid: [
        ["", "Sales"],
        ["May", "1.200,5"],
      ],
    }),
  ).toBe("“1.200,5” in Sales is not a number.");
  expect(cellsProblem({ mark: "bar", grid: [["Month"], ["May"]] })).toMatch(/numbers in the next ones/);
});
it("opens a chart made of cells again, and leaves an agent's own as it is", () => {
  const one = {
    mark: "line",
    grid: [
      ["Month", "Sales"],
      ["May", 9],
      ["May", 7],
    ],
  };
  const two = {
    mark: "bar",
    grid: [
      ["", "Plan", "Real"],
      ["May", 9, ""],
      ["June", "", 7],
    ],
  };
  for (const cells of [one, two]) {
    const { encoding, ...rest } = cellsData(cells) as { encoding: object };
    expect(cellsOf("chart", { encoding, ...rest })).toEqual(cells);
  }
  const agents = { mark: "bar", data: { values: [{ x: "a", y: 1 }] }, encoding: { x: { field: "x" }, y: { field: "y" } } };
  expect(cellsOf("chart", agents)).toBeUndefined();
  expect(cellsOf("chart", { ...(cellsData(one) as object), width: 300 })).toBeUndefined();
  expect(cellsOf("chart", { mark: { type: "bar" }, data: { values: [null] } })).toBeUndefined();
});
