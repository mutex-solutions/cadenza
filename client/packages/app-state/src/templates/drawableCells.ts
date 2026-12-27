// Cells somebody is still typing, as far as they can be drawn. Only the web app shows the page beside its form.
import { amount, cellText, trimmed, type Cells } from "./cells.ts";

/** A column without a name is called by its number, and what is no number is left out of a chart. */
export function drawableCells(cells: Cells): Cells {
  const [names = [], ...rows] = trimmed(cells);
  return {
    ...cells,
    grid: [
      names.map((n, i) => (cellText(n).trim() || (cells.mark && !i) ? n : `Column ${i + 1}`)),
      ...rows.map((row) => row.map((c, i) => (cells.mark && i && Number.isNaN(amount(c)) ? null : c))),
    ],
  };
}
