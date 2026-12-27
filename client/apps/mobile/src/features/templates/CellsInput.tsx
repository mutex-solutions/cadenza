// A table or a chart of a form: names of columns, then one card a row. A phone can't show a wide grid to type in, and
// its inputs drop the tabs of copied cells, so these come in through a button.
import { useState } from "react";
import { View } from "react-native";
import * as Clipboard from "expo-clipboard";
import { MARKS, cellsProblem, cellText, noCells, pasteCells, plainName, readCells, type Cells } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { Button } from "../../ui/Button";
import { Field } from "../../ui/Field";
import { Note } from "../../ui/Note";
import { Segmented } from "../../ui/Segmented";
import { SectionLabel } from "../../ui/SectionLabel";

const words = S.templates;
const STEP = 20;

export function CellsInput({ cells, max, change }: { cells: Cells; max?: number; change: (cells: Cells) => void }) {
  const { grid, mark } = cells;
  const [shown, show] = useState(STEP);
  const [nothing, setNothing] = useState(false);
  const width = Math.max(...grid.map((r) => r.length));
  const names = Array.from({ length: width }, (_, j) => cellText(grid[0]?.[j]).trim() || `Column ${j + 1}`);
  const put = (next: Cells["grid"]) => change({ ...cells, grid: next });
  const field = (i: number, j: number) => (
    <Field
      key={j}
      label={i ? `Row ${i}, ${names[j]}` : `Column ${j + 1}`}
      value={cellText(grid[i]?.[j])}
      onChangeText={(text) => put(pasteCells(grid, i, j, [[text]]))}
    />
  );
  async function paste() {
    const text = await Clipboard.getStringAsync();
    setNothing(!text.trim());
    // Below what is there already: nothing that was typed is written over.
    if (text.trim()) put(noCells(cells) ? readCells(text) : pasteCells(grid, grid.length, 0, readCells(text)));
  }
  const rows = grid.length - 1;
  const problem = noCells(cells) ? undefined : cellsProblem(cells, max);
  return (
    <View style={{ gap: 8 }}>
      <Note>{mark ? words.chartHint : words.cellsHint}</Note>
      <Button title={words.pasteCells} onPress={() => void paste()} />
      {nothing ? <Note>{words.nothingCopied}</Note> : null}
      {mark ? (
        <Segmented
          label={words.chartKind}
          options={MARKS.map((m) => ({ value: m, label: plainName(m) }))}
          value={mark}
          onChange={(m) => change({ ...cells, mark: m })}
        />
      ) : null}
      {names.map((_, j) => field(0, j))}
      <Button title={words.addColumn.slice(2)} onPress={() => put(pasteCells(grid, 0, width, [[""]]))} />
      {grid.slice(1, shown + 1).map((_, i) => (
        <View key={i} style={{ gap: 4 }}>
          <SectionLabel inSheet>{`Row ${i + 1}`}</SectionLabel>
          {names.map((_, j) => field(i + 1, j))}
          <Button size="small" title={`${words.remove} row ${i + 1}`} onPress={() => put(grid.filter((_, k) => k !== i + 1))} />
        </View>
      ))}
      {rows > shown ? <Button title={words.moreRows(rows - shown)} onPress={() => show(shown + STEP)} /> : null}
      {problem ? <Note>{problem}</Note> : null}
      <Button
        title={words.addRow.slice(2)}
        onPress={() => {
          show(Math.max(shown, grid.length));
          put(pasteCells(grid, grid.length, 0, [[""]]));
        }}
      />
    </View>
  );
}
