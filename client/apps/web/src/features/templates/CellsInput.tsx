// A table or a chart as cells to type in. Copied cells of a spreadsheet can be pasted into any of them.
import { useId, useState, type ClipboardEvent } from "react";
import { MARKS, cellsProblem, cellText, emptyCells, pasteCells, plainName, readCells, unnamedColumn, type Cells } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import type { Field } from "./fields.ts";
import { RemoveButton } from "./RemoveButton.tsx";
const words = S.templates;
/** So many rows are drawn at once: a pasted table of hundreds would stop the page. */
const STEP = 50;

export function CellsInput({ field: f, value, change }: { field: Field; value: Cells | undefined; change: (cells: Cells) => void }) {
  const cells = value ?? emptyCells(f.type);
  const { grid, mark } = cells;
  const [shown, show] = useState(STEP);
  const width = Math.max(...grid.map((r) => r.length));
  const names = Array.from({ length: width }, (_, j) => cellText(grid[0]?.[j]).trim() || `Column ${j + 1}`);
  const put = (next: Cells["grid"]) => change({ ...cells, grid: next });
  const without = (column: number) => put(grid.map((r) => r.filter((_, j) => j !== column)));
  const problem = value && cellsProblem(cells, f.max);
  // Said at the column itself: under a long table nobody finds it.
  const unnamed = problem ? unnamedColumn(cells) : -1;
  const reason = useId();
  const cell = (i: number, j: number) => (
    <input
      className="in"
      aria-label={i ? `Row ${i}, ${names[j]}` : `Column ${j + 1}`}
      placeholder={i ? undefined : `Column ${j + 1}`}
      aria-invalid={(!i && j === unnamed) || undefined}
      aria-describedby={!i && j === unnamed ? reason : undefined}
      value={cellText(grid[i]?.[j])}
      onChange={(e) => put(pasteCells(grid, i, j, [[e.target.value]]))}
      onPaste={(e: ClipboardEvent) => {
        const pasted = readCells(e.clipboardData.getData("text/plain"));
        if (pasted.length < 2 && (pasted[0]?.length ?? 0) < 2) return;
        e.preventDefault();
        put(pasteCells(grid, i, j, pasted));
      }}
    />
  );
  const rows = grid.length - 1;
  return (
    <div className="cells">
      <p className="note">{mark ? words.chartHint : words.cellsHint}</p>
      {mark && (
        <label>
          {words.chartKind}
          <select className="in" value={mark} onChange={(e) => change({ ...cells, mark: e.target.value })}>
            {MARKS.map((m) => (
              <option key={m} value={m}>
                {plainName(m)}
              </option>
            ))}
          </select>
        </label>
      )}
      <div className="scroll">
        <table>
          <thead>
            <tr>
              {names.map((_, j) => (
                <th key={j}>
                  {cell(0, j)}
                  {j === unnamed && (
                    <p role="status" id={reason}>
                      {problem}
                    </p>
                  )}
                </th>
              ))}
              <td />
            </tr>
          </thead>
          <tbody>
            {grid.slice(1, shown + 1).map((_, i) => (
              <tr key={i}>
                {names.map((_, j) => (
                  <td key={j}>{cell(i + 1, j)}</td>
                ))}
                <td>
                  <RemoveButton what={`row ${i + 1}`} press={() => put(grid.filter((_, k) => k !== i + 1))} />
                </td>
              </tr>
            ))}
          </tbody>
          {width > 1 && (
            <tfoot>
              <tr>
                {names.map((name, j) => (
                  <td key={j}>
                    <RemoveButton what={name} press={() => without(j)} />
                  </td>
                ))}
                <td />
              </tr>
            </tfoot>
          )}
        </table>
      </div>
      {rows > shown && (
        <button type="button" className="link" onClick={() => show(shown + STEP)}>
          {words.moreRows(rows - shown)}
        </button>
      )}
      {/* A chart is wrong and right again as somebody types: the line stays, so the buttons below don't move. */}
      {(mark || (problem && unnamed < 0)) && <p role="status">{unnamed < 0 && problem}</p>}
      <div className="more">
        <button
          type="button"
          className="btn"
          onClick={() => {
            show(Math.max(shown, grid.length));
            put([...grid, []]);
          }}
        >
          {words.addRow}
        </button>
        <button type="button" className="btn" onClick={() => put(grid.map((r, i) => (i ? r : [...names.map((_, j) => r[j] ?? ""), ""])))}>
          {words.addColumn}
        </button>
      </div>
    </div>
  );
}
