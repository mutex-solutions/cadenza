/** The field a @name is typed in, with what is wrong with it and names to press on instead. */
import { useEffect, useId, useRef, type ReactNode } from "react";
import type { NameChoiceState } from "@cadenza/app-state";
import "./names.css";

export function NameInput({
  label,
  state: s,
  hint,
  focus,
  onType,
  onPick,
}: {
  label: string;
  state: Pick<NameChoiceState, "typed" | "error" | "offer" | "names" | "busy">;
  hint?: ReactNode;
  /** Takes the focus when it appears. */
  focus?: boolean;
  onType: (text: string) => void;
  onPick: (name: string) => void;
}) {
  const id = useId();
  const input = useRef<HTMLInputElement>(null);
  useEffect(() => {
    if (focus) input.current?.focus();
  }, [focus]);
  return (
    <div className="fld name-fld">
      <label htmlFor={id}>{label}</label>
      <span className="name-at">
        <input
          ref={input}
          id={id}
          className="field"
          value={s.typed}
          onChange={(e) => onType(e.target.value)}
          // Typed while it is being saved, it would be lost.
          readOnly={s.busy}
          aria-invalid={s.error ? true : undefined}
          aria-describedby={[hint ? `${id}-h` : "", s.error ? `${id}-e` : ""].filter(Boolean).join(" ") || undefined}
          autoCapitalize="none"
          autoComplete="off"
          spellCheck={false}
        />
      </span>
      {hint && !s.error && (
        <p id={`${id}-h`} className="fld-h">
          {hint}
        </p>
      )}
      {s.error && (
        <p id={`${id}-e`} className="error" role="alert">
          {s.error}
        </p>
      )}
      {s.names.length > 0 && (
        <p className="name-offer">
          {s.offer}
          {s.names.map((n) => (
            <button
              key={n}
              type="button"
              className="btn sm"
              disabled={s.busy}
              onClick={() => {
                onPick(n);
                input.current?.focus();
              }}
            >
              @{n}
            </button>
          ))}
        </p>
      )}
    </div>
  );
}
