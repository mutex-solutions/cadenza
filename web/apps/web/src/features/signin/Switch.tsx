/** An on/off switch with its label and explanation, as a settings row. */
export function Switch({
  label,
  hint,
  on,
  disabled,
  onChange,
}: {
  label: string;
  hint?: string;
  on: boolean;
  disabled?: boolean;
  onChange: (on: boolean) => void;
}) {
  return (
    <div className="cell">
      <span className="tx">
        {label}
        {hint && <small>{hint}</small>}
      </span>
      <button
        type="button"
        className="sw"
        role="switch"
        aria-checked={on}
        aria-label={label}
        disabled={disabled}
        onClick={() => onChange(!on)}
      />
    </div>
  );
}
