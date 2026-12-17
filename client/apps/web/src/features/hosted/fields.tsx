import type { ReactNode } from "react";
import "./hosted.css";

/** A labelled, required text field (one line or several). */
export function Field(props: {
  id: string;
  label: string;
  value: string;
  onChange: (v: string) => void;
  type?: "text" | "email" | "url";
  multiline?: boolean;
  autoComplete?: string;
}) {
  const { id, label, value, onChange, type = "text", multiline, autoComplete } = props;
  return (
    <div className="field">
      <label htmlFor={id}>{label}</label>
      {multiline ? (
        <textarea id={id} rows={5} value={value} onChange={(e) => onChange(e.target.value)} required />
      ) : (
        <input id={id} type={type} value={value} autoComplete={autoComplete} onChange={(e) => onChange(e.target.value)} required />
      )}
    </div>
  );
}

/** A required statement the person confirms by ticking it. */
export function Check({
  id,
  checked,
  onChange,
  children,
}: {
  id: string;
  checked: boolean;
  onChange: (v: boolean) => void;
  children: ReactNode;
}) {
  return (
    <div className="field check">
      <input id={id} type="checkbox" checked={checked} onChange={(e) => onChange(e.target.checked)} required />
      <label htmlFor={id}>{children}</label>
    </div>
  );
}
