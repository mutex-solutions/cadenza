// Fields and one level of repeated rows. File bytes go through the same uploader as the library.
import { useId, useState } from "react";
import { S } from "@cadenza/strings";
import { useServices } from "../../app/services.tsx";
import { plainName } from "@cadenza/app-state";
import { errorLine } from "@cadenza/app-transport";

import type { Field, Values } from "./fields.ts";
const words = S.templates;
interface Props {
  field: Field;
  value: unknown;
  change: (v: unknown) => void;
  busy: (delta: number) => void;
}
export function FieldInput({ field: f, value, change, busy }: Props) {
  const id = useId();
  const { upload } = useServices();
  const [error, fail] = useState("");
  const name = f.label || plainName(f.name);
  const attrs = {
    id,
    "aria-label": name,
    className: "in",
    placeholder: f.hint,
    required: f.required,
    value: typeof value === "string" || typeof value === "number" ? value : "",
    onChange: (e: { target: { value: string } }) => change(e.target.value),
  };
  function children(values: Values, update: (v: Values) => void) {
    return f.fields?.map((child) => (
      <FieldInput
        key={child.name}
        field={child}
        value={values[child.name]}
        busy={busy}
        change={(v) => update({ ...values, [child.name]: v })}
      />
    ));
  }
  function input() {
    switch (f.type) {
      case "record":
        return <div className="list">{children((value ?? {}) as Values, change)}</div>;
      case "list": {
        const rows = (value ?? []) as Values[];
        return (
          <div className="list">
            {!rows.length && <p className="note">{words.nothing}</p>}
            {rows.map((row, i) => (
              <fieldset key={i}>
                <legend>
                  {name} {i + 1}
                </legend>
                {children(row, (v) => change(rows.map((r, j) => (j === i ? v : r))))}
                <button type="button" className="link" onClick={() => change(rows.filter((_, j) => j !== i))}>
                  {words.remove}
                </button>
              </fieldset>
            ))}
            <button className="btn" type="button" disabled={rows.length >= (f.max || 100)} onClick={() => change([...rows, {}])}>
              {f.name === "numbers" ? words.addNumber : words.addRow}
            </button>
          </div>
        );
      }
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
        return (
          <>
            <input
              id={id}
              aria-label={name}
              type="file"
              accept={{ picture: "image/*", video: "video/mp4", webpage: "text/html", file: "" }[f.type]}
              onChange={(e) => {
                const file = e.target.files?.[0];
                if (!file) return;
                busy(1);
                fail("");
                change(undefined);
                void upload([file])
                  .then(
                    (files) => change(files[0]),
                    (err) => fail(errorLine(err)),
                  )
                  .finally(() => busy(-1));
              }}
            />
            {error && <p role="alert">{error}</p>}
          </>
        );
      case "boolean":
        return <input id={id} type="checkbox" checked={!!value} onChange={(e) => change(e.target.checked)} />;
      case "long":
      case "lines":
      case "json":
        return <textarea {...attrs} maxLength={f.type === "long" ? f.max || undefined : undefined} />;
      case "number":
        return (
          <input {...attrs} type="number" step="any" onChange={(e) => change(e.target.value === "" ? undefined : e.target.valueAsNumber)} />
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
