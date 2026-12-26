import { useEffect, useId, useRef, useState, type InputHTMLAttributes, type ReactNode } from "react";

export interface TextFieldProps extends Omit<InputHTMLAttributes<HTMLInputElement>, "className"> {
  /** Extra classes on the input, after `field`. */
  inputClass?: string;
  /** The label above the field; it names the field for screen readers. */
  label: ReactNode;
  /** Smaller words under the field. */
  hint?: ReactNode;
  /** An error for this field: shown under it and read with it. */
  error?: string;
  /** Monospace, for codes and tokens. */
  mono?: boolean;
}

/** A labelled text field, full width. */
export function TextField({ label, hint, error, mono, inputClass, id, type = "text", ...rest }: TextFieldProps) {
  const input = useRef<HTMLInputElement>(null);
  // Each press on the form's button draws the error anew, so a screen reader also hears the same one again.
  const [presses, setPresses] = useState(0);
  useEffect(() => {
    const form = input.current?.form;
    const pressed = () => setPresses((n) => n + 1);
    form?.addEventListener("submit", pressed);
    return () => form?.removeEventListener("submit", pressed);
  }, []);
  const auto = useId();
  const fid = id ?? auto;
  const hid = `${fid}-h`;
  const eid = `${fid}-e`;
  const described = [hint ? hid : "", error ? eid : ""].filter(Boolean).join(" ") || undefined;
  return (
    <div className="fld">
      <label htmlFor={fid}>{label}</label>
      <input
        ref={input}
        id={fid}
        type={type}
        className={`field${mono ? " mono" : ""}${inputClass ? ` ${inputClass}` : ""}`}
        aria-invalid={error ? true : undefined}
        aria-describedby={described}
        {...rest}
      />
      {hint && (
        <p id={hid} className="fld-h">
          {hint}
        </p>
      )}
      {error && (
        <p key={presses} id={eid} className="error" role="alert">
          {error}
        </p>
      )}
    </div>
  );
}
