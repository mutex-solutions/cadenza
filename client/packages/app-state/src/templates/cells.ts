// A table or a chart as cells somebody types or pastes: the first row holds the names of the columns. Both apps use it.
import { exactNumber, written } from "@cadenza/app-transport";

type Cell = string | number | boolean | null;
export interface Cells {
  /** What a chart draws; a table has none. */
  mark?: string;
  grid: Cell[][];
}
export const MARKS = ["bar", "line", "point"];
const MAX_COLUMNS = 30;
const MAX_ROWS = 500;

export const cellText = (c: Cell | undefined): string => String(written(c) ?? "");
const filled = (c: Cell | undefined) => cellText(c).trim() !== "";

export const emptyCells = (block: string): Cells => ({
  ...(block === "chart" && { mark: "bar" }),
  grid: [
    ["", ""],
    ["", ""],
  ],
});

/** The cells of copied text: a spreadsheet puts a tab between cells and quotes one that holds a tab or a new line. */
export function readCells(text: string): string[][] {
  const rows: string[][] = [[]];
  const cell = /(?:"((?:[^"]|"")*)"(?=[\t\r\n]|$)|([^\t\r\n]*))(\t|\r\n|\n|\r|$)/y;
  for (;;) {
    const m = cell.exec(text);
    if (!m) break;
    rows.at(-1)?.push(m[1]?.replaceAll('""', '"') ?? m[2] ?? "");
    if (!m[3]) break;
    if (m[3] !== "\t") rows.push([]);
  }
  // Copied rows end with a new line.
  if (rows.length > 1 && rows.at(-1)?.join("") === "") rows.pop();
  return rows;
}

/** Puts pasted cells over the ones from here on; the grid grows to hold them, with every row as wide as the others. */
export function pasteCells(grid: Cell[][], row: number, column: number, pasted: string[][]): Cell[][] {
  const width = Math.max(...grid.map((r) => r.length), column + Math.max(...pasted.map((r) => r.length)));
  return Array.from({ length: Math.max(grid.length, row + pasted.length) }, (_, i) =>
    Array.from({ length: width }, (_, j) => pasted[i - row]?.[j - column] ?? grid[i]?.[j] ?? ""),
  );
}

/** Without the empty rows and columns at the end, where somebody would have typed on. */
export function trimmed({ grid }: Cells): Cell[][] {
  const width = Math.max(0, ...grid.map((r) => r.findLastIndex(filled) + 1));
  return grid.slice(0, grid.findLastIndex((r) => r.some(filled)) + 1).map((r) => Array.from({ length: width }, (_, i) => r[i] ?? null));
}
export const noCells = (cells: Cells): boolean => !trimmed(cells).length;

/** Thousands in one country and a fraction in the next: "1.200" and "1,200". */
const TWO_WAYS = /^[-+]?[1-9]\d{0,2}[.,]\d{3}$/;

/** A cell without the commas between its thousands. */
function plainAmount(c: Cell | undefined): string {
  const text = cellText(c).trim();
  return !TWO_WAYS.test(text) && /^[-+]?[1-9]\d{0,2}(,\d{3})+(\.\d+)?$/.test(text) ? text.replaceAll(",", "") : text;
}

/** A cell of a chart as a number: "1,200.5" is one, an empty cell is none (null), and words are NaN, like what can be read two ways. */
export function amount(c: Cell | undefined): number | null {
  if (typeof c === "number") return c;
  const text = plainAmount(c);
  if (!text) return null;
  return TWO_WAYS.test(text) ? NaN : Number(text);
}

/** The first column that holds something and has no name, or -1. A chart's first column needs none. */
export const unnamedColumn = (cells: Cells): number => trimmed(cells)[0]?.findIndex((n, i) => !filled(n) && !(cells.mark && i === 0)) ?? -1;

/** What is still wrong, in one sentence; undefined when the cells can be shown. */
export function cellsProblem(cells: Cells, max?: number): string | undefined {
  const [names = [], ...rows] = trimmed(cells);
  const most = max || MAX_ROWS;
  const unnamed = unnamedColumn(cells);
  if (unnamed >= 0) return `Name column ${unnamed + 1}.`;
  if (names.length > MAX_COLUMNS) return `Use up to ${MAX_COLUMNS} columns. There are ${names.length}.`;
  if (rows.length > most) return `Use up to ${most} rows. There are ${rows.length}.`;
  if (!cells.mark) return undefined;
  if (names.length < 2 || !rows.length) return "Put names in the first column and numbers in the next ones.";
  for (const row of rows)
    for (let i = 1; i < names.length; i++)
      if (!Number.isFinite(amount(row[i]) ?? 0)) return `“${cellText(row[i])}” in ${cellText(names[i])} is not a number.`;
  if (!rows.some((row) => row.slice(1).some(filled))) return "Put names in the first column and numbers in the next ones.";
  return undefined;
}

/** The chart in the words of Vega-Lite, which the viewers draw. One column of numbers, or several side by side. */
function chart(mark: string, [names = [], ...rows]: Cell[][]) {
  const several = names.length > 2;
  const values = rows.flatMap((row) =>
    names.slice(1).flatMap((series, i) => {
      const n = amount(row[i + 1]);
      const value = n === null ? n : exactNumber(plainAmount(row[i + 1]));
      return value === null ? [] : [{ label: cellText(row[0]), value, ...(several && { series: cellText(series) }) }];
    }),
  );
  return {
    mark: { type: mark, tooltip: true, ...(mark === "line" && { point: true }) },
    data: { values },
    encoding: {
      x: { field: "label", type: "nominal", sort: null, title: cellText(names[0]) || null },
      y: { field: "value", type: "quantitative", title: several ? null : cellText(names[1]) },
      ...(several && { color: { field: "series", type: "nominal", sort: null, title: null } }),
      ...(several && mark === "bar" && { xOffset: { field: "series", type: "nominal", sort: null } }),
    },
  };
}

/** What the server is sent. Typed cells of a table stay as they were typed: "007" and "2026" are not made numbers. */
export function cellsData(cells: Cells): unknown {
  const grid = trimmed(cells);
  if (cells.mark) return chart(cells.mark, grid);
  const [columns = [], ...rows] = grid;
  return { columns: columns.map(cellText), rows };
}

/** The same whatever order the keys are in: the server sorts them. */
const canonical = (v: unknown): string =>
  JSON.stringify(v, (_, x: unknown) =>
    x && typeof x === "object" && !Array.isArray(x) ? Object.fromEntries(Object.entries(x).sort(([a], [b]) => (a < b ? -1 : 1))) : x,
  );

interface Drawn {
  mark?: { type?: string };
  data?: { values?: { label: string; value: number; series?: string }[] };
  encoding?: { x?: { title?: string | null }; y?: { title?: string | null } };
}

/** The cells of data that is on a page. Undefined for a chart that wasn't made of cells: an agent's can be anything. */
export function cellsOf(block: string, data: unknown): Cells | undefined {
  if (block !== "chart") {
    const { columns, rows } = data as { columns: Cell[]; rows?: Cell[][] };
    return { grid: [columns, ...(rows ?? [])] };
  }
  const { mark, data: from, encoding } = (data ?? {}) as Drawn;
  const values = from?.values;
  if (!mark?.type || !MARKS.includes(mark.type) || !Array.isArray(values) || !values.length) return undefined;
  const series = [...new Set(values.map((v) => v?.series ?? encoding?.y?.title ?? ""))];
  const rows: Cell[][] = [];
  for (const v of values) {
    const at = series.indexOf(v?.series ?? encoding?.y?.title ?? "") + 1;
    let row = rows.at(-1);
    if (!row || row[0] !== v?.label || row.slice(at).some(filled)) rows.push((row = [v?.label, ...series.map(() => "")]));
    row[at] = v?.value ?? "";
  }
  const cells = { mark: mark.type, grid: [[encoding?.x?.title ?? "", ...series], ...rows] };
  return canonical(cellsData(cells)) === canonical(data) ? cells : undefined;
}
