/** The field a @name is typed in, with what is wrong with it and names to press on instead. */
import { useEffect, useId, useLayoutEffect, useRef, useState, type ReactNode, type RefObject } from "react";
import type { NameChoiceState } from "@cadenza/app-state";
import { breakAtDots } from "./breakAtDots.tsx";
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
  const cut = useCut(input, s.typed);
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
      {/* A name that goes live is read whole first. A screen reader reads the field whole anyway. */}
      {cut && (
        <p className="name-full" aria-hidden="true">
          {breakAtDots(`@${s.typed.replace(/^@/, "")}`)}
        </p>
      )}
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
              {/* One text: Safari doesn't break a long name inside a line made of two. */}
              {`@${n}`}
            </button>
          ))}
        </p>
      )}
    </div>
  );
}

/** Whether the field is too narrow for what it holds, as with large text on a phone. */
function useCut(input: RefObject<HTMLInputElement | null>, text: string): boolean {
  const [cut, setCut] = useState(false);
  useLayoutEffect(() => {
    const el = input.current;
    if (!el) return;
    const look = () => setCut(el.scrollWidth > el.clientWidth);
    look();
    if (typeof ResizeObserver === "undefined") return;
    const sizes = new ResizeObserver(look);
    sizes.observe(el);
    return () => sizes.disconnect();
  }, [input, text]);
  return cut;
}
