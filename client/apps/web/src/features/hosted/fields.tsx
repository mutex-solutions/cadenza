import { useState, type FormEvent, type ReactNode } from "react";
import "./hosted.css";

type FormField = HTMLInputElement | HTMLTextAreaElement | HTMLSelectElement;

/** A field's name in a sentence: its label, without the hint after a colon or in brackets. */
function fieldName(field: FormField): string {
  const label = field.labels?.[0]?.textContent ?? "";
  return label.split(/:| \(/)[0]?.trim() || "This field";
}

function listOf(names: string[]): string {
  return names.length > 1 ? `${names.slice(0, -1).join(", ")} and ${names[names.length - 1]}` : (names[0] ?? "");
}

/**
 * Everything that stops the form being sent, one sentence each: every empty field by name, a mistyped email or
 * address, and statements left unticked. Focus goes to the first field to fix.
 */
function formProblems(form: HTMLFormElement): string[] {
  const missing: string[] = [];
  const wrong = new Set<string>();
  let first: FormField | undefined;
  for (const field of form.querySelectorAll<FormField>("[required]")) {
    if (field.validity.valid && field.value.trim()) continue;
    first ??= field;
    if (field.type === "checkbox") wrong.add("Confirm all required statements.");
    else if (field.validity.typeMismatch)
      wrong.add(field.type === "email" ? "Enter a valid email address." : "Enter a full address, including https://.");
    else missing.push(fieldName(field));
  }
  first?.focus();
  const empty = missing.length > 1 ? `These are required: ${listOf(missing)}.` : missing.length ? `${missing[0]} is required.` : "";
  return [...(empty ? [empty] : []), ...wrong];
}

/** Sends a form with run once nothing stops it, and says what does. */
export function useChecked(run: () => unknown): { problems: string[]; submit: (e: FormEvent<HTMLFormElement>) => void } {
  const [problems, setProblems] = useState<string[]>([]);
  const submit = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    const found = formProblems(e.currentTarget);
    setProblems(found);
    if (!found.length) void run();
  };
  return { problems, submit };
}

/** What formProblems found, read out as one alert. */
export function Problems({ list }: { list: readonly string[] }) {
  if (list.length === 0) return null;
  return (
    <div className="form-problems" role="alert">
      {list.map((p) => (
        <p key={p}>{p}</p>
      ))}
    </div>
  );
}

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
    <div className="fld">
      <label htmlFor={id}>{label}</label>
      {multiline ? (
        <textarea id={id} className="field" rows={5} value={value} onChange={(e) => onChange(e.target.value)} required />
      ) : (
        <input
          id={id}
          className="field"
          type={type}
          value={value}
          autoComplete={autoComplete}
          onChange={(e) => onChange(e.target.value)}
          required
        />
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
    <div className="check-row">
      <input id={id} type="checkbox" checked={checked} onChange={(e) => onChange(e.target.checked)} required />
      <label htmlFor={id}>{children}</label>
    </div>
  );
}
