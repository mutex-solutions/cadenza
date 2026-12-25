import type { KeyboardEvent } from "react";

/** The arrows move between the choices; picking stays with enter and space, because a pick can save at once. */
function onKey(e: KeyboardEvent<HTMLButtonElement>): void {
  const step = { ArrowDown: 1, ArrowRight: 1, ArrowUp: -1, ArrowLeft: -1 }[e.key];
  if (!step || e.ctrlKey || e.metaKey || e.altKey) return;
  const all = [...(e.currentTarget.parentElement?.querySelectorAll<HTMLElement>("[role=radio]:not(:disabled)") ?? [])];
  all[(all.indexOf(e.currentTarget) + step + all.length) % all.length]?.focus();
  e.preventDefault();
}

/** One choice in a radio list: a label, an optional second line, and a check when picked. */
export function Radio({
  checked,
  onPick,
  label,
  sub,
  disabled,
}: {
  checked: boolean;
  onPick: () => void;
  label: string;
  sub?: string;
  disabled?: boolean;
}) {
  return (
    <button type="button" role="radio" aria-checked={checked} disabled={disabled} onClick={onPick} onKeyDown={onKey}>
      <span className="cz-rl">
        {label}
        {sub && <small>{sub}</small>}
      </span>
      {checked && <span aria-hidden="true">✓</span>}
    </button>
  );
}
