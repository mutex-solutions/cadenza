import type { ReactNode } from "react";
import { Switch } from "./Switch.tsx";

export interface SwitchRowProps {
  /** The setting's name; it also names the switch. */
  label: string;
  /** What on and off mean, under the name. */
  hint?: ReactNode;
  on: boolean;
  onToggle: () => void;
  disabled?: boolean;
  /** The switch's name when the row's label alone is ambiguous ("Agents can publish to Acme share"). */
  switchLabel?: string;
}

/** A cell with a setting's name, what it means, and its switch at the end (Settings). */
export function SwitchRow({ label, hint, on, onToggle, disabled, switchLabel }: SwitchRowProps) {
  return (
    <div className="cell cell-stack">
      <span className="tx">
        <span>{label}</span>
        {hint && <small>{hint}</small>}
      </span>
      <Switch on={on} label={switchLabel ?? label} onToggle={onToggle} disabled={disabled} />
    </div>
  );
}
