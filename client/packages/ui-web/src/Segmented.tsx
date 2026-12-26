import { useRef, type KeyboardEvent } from "react";

interface Segment<T extends string> {
  value: T;
  label: string;
}

export interface SegmentedProps<T extends string> {
  /** Names the group for screen readers, e.g. "Text size". */
  label: string;
  options: readonly Segment<T>[];
  value: T;
  onChange: (value: T) => void;
  small?: boolean;
  disabled?: boolean;
  /** A choice is being saved: another is taken after it. Unlike disabled, the focus stays where it is. */
  busy?: boolean;
}

/** One choice of a few, side by side: a radio group where arrow keys move and choose, Tab enters on the chosen one. */
export function Segmented<T extends string>({ label, options, value, onChange, small, disabled, busy }: SegmentedProps<T>) {
  const box = useRef<HTMLDivElement>(null);
  const onKey = (e: KeyboardEvent<HTMLButtonElement>) => {
    const step = e.key === "ArrowRight" || e.key === "ArrowDown" ? 1 : e.key === "ArrowLeft" || e.key === "ArrowUp" ? -1 : 0;
    if (!step || disabled) return;
    e.preventDefault();
    if (busy) return;
    const i = Math.max(
      0,
      options.findIndex((o) => o.value === value),
    );
    const next = options[(i + step + options.length) % options.length];
    if (!next) return;
    onChange(next.value);
    box.current?.querySelectorAll<HTMLButtonElement>("button")[options.indexOf(next)]?.focus();
  };
  // With none chosen Tab enters on the first one, and chooses nothing.
  const chosen = options.some((o) => o.value === value);
  return (
    <div ref={box} className={`seg${small ? " sm" : ""}`} role="radiogroup" aria-label={label} aria-busy={busy || undefined}>
      {options.map((o, i) => (
        <button
          key={o.value}
          type="button"
          role="radio"
          aria-checked={o.value === value}
          tabIndex={o.value === value || (i === 0 && !chosen) ? 0 : -1}
          disabled={disabled}
          onKeyDown={onKey}
          onClick={() => !busy && o.value !== value && onChange(o.value)}
        >
          {o.label}
        </button>
      ))}
    </div>
  );
}
