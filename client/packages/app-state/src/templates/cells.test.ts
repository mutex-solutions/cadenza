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
  expect(cellsProblem({ grid: [Array.from({ length: 30 }, (_, i) => `Column ${i}`)] })).toBeUndefined();
  expect(
    cellsProblem({
      grid: [
        ["", "Price"],
        ["Tea", 3],
      ],
    }),
  ).toBe("Name column 1.");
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
it("asks when a chart's number can be read two ways", () => {
  const chart = (value: string | number) => ({
    mark: "bar",
    grid: [
      ["", "Sales"],
      ["May", value],
    ],
  });
  for (const unclear of ["1.200", "1,200", " 950.000", "-12.345", "0,125"])
    expect(cellsProblem(chart(unclear))).toBe(`“${unclear}” in Sales is not a number.`);
  const drawn = (value: string | number) => {
    expect(cellsProblem(chart(value))).toBeUndefined();
    return (cellsData(chart(value)) as { data: { values: { value: number }[] } }).data.values[0]?.value;
  };
  expect(["1200", "1.2", "0.125", "1234.567", "1,200.5", "1,200,000"].map(drawn)).toEqual([1200, 1.2, 0.125, 1234.567, 1200.5, 1200000]);
  // A number that is on a page already is no typed text.
  expect(drawn(1.234)).toBe(1.234);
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
