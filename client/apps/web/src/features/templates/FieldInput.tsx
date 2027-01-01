// Fields and one level of repeated rows.
import { useId } from "react";
import { S } from "@cadenza/strings";
import { plainName, type Cells } from "@cadenza/app-state";
import { exactNumber, written } from "@cadenza/app-transport";
import type { FileRef } from "@cadenza/app-transport/api";
import { CellsInput } from "./CellsInput.tsx";
import { FileField } from "./FileField.tsx";
import { ListInput } from "./ListInput.tsx";
import { valueOf, wrong, type Field, type Values } from "./fields.ts";
const words = S.templates;
interface Props {
  field: Field;
  value: unknown;
  change: (v: unknown) => void;
  busy: (delta: number) => void;
}
export function FieldInput({ field: f, value, change, busy }: Props) {
  const id = useId();
  const name = f.label || plainName(f.name);
  const attrs = {
    id,
    "aria-label": name,
    className: "in",
    placeholder: f.hint,
    required: f.required,
    value: typeof value === "string" || typeof value === "number" ? written(value) : "",
    onChange: (e: { target: { value: string } }) => change(e.target.value),
  };
  function children(values: Values, update: (v: Values) => void) {
    return f.fields?.map((child) => (
      <FieldInput
        key={child.name}
        field={child}
        value={valueOf(values, child)}
        busy={busy}
        change={(v) => update({ ...values, [child.name]: v })}
      />
    ));
  }
  function input() {
    switch (f.type) {
      case "record":
        return <div className="list">{children((value ?? {}) as Values, change)}</div>;
      case "list":
        return <ListInput field={f} name={name} rows={(value ?? []) as Values[]} change={change} inputs={children} />;
      case "table":
      case "chart":
        return <CellsInput field={f} value={value as Cells | undefined} change={change} />;
      case "choice":
        return (
          <select {...attrs}>
            <option value="">{words.choose}</option>
            {f.choices?.map((c) => (
              <option key={c}>{c}</option>
            ))}
          </select>
        );
      case "picture":
      case "video":
      case "webpage":
      case "file":
        return <FileField id={id} type={f.type} value={value as FileRef | undefined} change={change} busy={busy} />;
      case "boolean":
        return <input id={id} type="checkbox" checked={!!value} onChange={(e) => change(e.target.checked)} />;
      case "long":
      case "lines":
      case "json":
        return (
          <>
            {f.type === "json" && f.hint && <p className="note">{f.hint}</p>}
            <textarea {...attrs} maxLength={f.type === "long" ? f.max || undefined : undefined} />
            {wrong(f, { [f.name]: value }) && <p role="status">{words.notJson}</p>}
          </>
        );
      case "number":
        return (
          <input
            {...attrs}
            type="number"
            step="any"
            onChange={(e) => change(e.target.value === "" ? undefined : exactNumber(e.target.value))}
          />
        );
      default:
        return <input {...attrs} type={f.type === "link" ? "url" : f.type === "date" ? "date" : "text"} maxLength={f.max || undefined} />;
    }
  }
  return (
    <div>
      <label htmlFor={id}>
        {name}
        {f.required && (
          <>
            {" "}
            <small>{words.needed.toLowerCase()}</small>
          </>
        )}
      </label>
      {input()}
    </div>
  );
}
