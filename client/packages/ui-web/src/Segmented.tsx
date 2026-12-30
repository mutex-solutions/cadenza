import { useRef, type KeyboardEvent } from "react";
import { Icon, type IconName } from "./Icon.tsx";

interface Segment<T extends string> {
  value: T;
  label: string;
  icon?: IconName;
  /** A small word under the label, e.g. which one was asked for. */
  note?: string;
}

export interface SegmentedProps<T extends string> {
  /** Names the group for screen readers, e.g. "Text size". */
  label: string;
  options: readonly Segment<T>[];
  value: T;
  onChange: (value: T) => void;
  small?: boolean;
  disabled?: boolean;
  /** Keeps focus while saving. Use "interactive" when the caller can queue another choice. */
  busy?: boolean | "interactive";
  /** Also says a press on the chosen one: it may have been changed elsewhere since it was read. */
  again?: boolean;
}

/** One choice of a few, side by side: a radio group where arrow keys move and choose, Tab enters on the chosen one. */
export function Segmented<T extends string>({ label, options, value, onChange, small, disabled, busy, again }: SegmentedProps<T>) {
  const box = useRef<HTMLDivElement>(null);
  const onKey = (e: KeyboardEvent<HTMLButtonElement>, i: number) => {
    const step = e.key === "ArrowRight" || e.key === "ArrowDown" ? 1 : e.key === "ArrowLeft" || e.key === "ArrowUp" ? -1 : 0;
    if (!step || disabled) return;
    e.preventDefault();
    if (busy === true) return;
    const next = options[(i + step + options.length) % options.length];
    if (!next) return;
    if (next.value !== value) onChange(next.value);
    box.current?.querySelectorAll<HTMLButtonElement>("button")[options.indexOf(next)]?.focus();
  };
  // With none chosen Tab enters on the first one, and chooses nothing.
  const chosen = options.some((o) => o.value === value);
  return (
    <div ref={box} className={`seg${small ? " sm" : ""}`} role="radiogroup" aria-label={label} aria-busy={!!busy || undefined}>
      {options.map((o, i) => (
        <button
          key={o.value}
          type="button"
          role="radio"
          aria-checked={o.value === value}
          tabIndex={!disabled && (o.value === value || (i === 0 && !chosen)) ? 0 : -1}
          disabled={disabled}
          onKeyDown={(e) => onKey(e, i)}
          onClick={() => busy !== true && (again || o.value !== value) && onChange(o.value)}
        >
          {o.icon && <Icon name={o.icon} size={16} />}
          {o.label}
          {o.note && <small>{o.note}</small>}
        </button>
      ))}
    </div>
  );
}
