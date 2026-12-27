// Rows of the same fields. Each row keeps its own inputs when one before it goes.
import { useState, type ReactNode } from "react";
import { S } from "@cadenza/strings";
import type { Field, Values } from "./fields.ts";
const words = S.templates;

export function ListInput({
  field: f,
  name,
  rows,
  change,
  inputs,
}: {
  field: Field;
  name: string;
  rows: Values[];
  change: (rows: Values[]) => void;
  inputs: (row: Values, update: (row: Values) => void) => ReactNode;
}) {
  const [ids, number] = useState(() => rows.map((_, i) => i));
  return (
    <div className="list">
      {!rows.length && <p className="note">{words.nothing}</p>}
      {rows.map((row, i) => (
        <fieldset key={ids[i]}>
          <legend>
            {name} {i + 1}
          </legend>
          {inputs(row, (v) => change(rows.map((r, j) => (j === i ? v : r))))}
          <button
            type="button"
            className="link"
            onClick={() => {
              number(ids.filter((_, j) => j !== i));
              change(rows.filter((_, j) => j !== i));
            }}
          >
            {words.remove}
          </button>
        </fieldset>
      ))}
      <button
        className="btn"
        type="button"
        disabled={rows.length >= (f.max || 100)}
        onClick={() => {
          number([...ids, Math.max(-1, ...ids) + 1]);
          change([...rows, {}]);
        }}
      >
        {f.name === "numbers" ? words.addNumber : words.addRow}
      </button>
    </div>
  );
}
