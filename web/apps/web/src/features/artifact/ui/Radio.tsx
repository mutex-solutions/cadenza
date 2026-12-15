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
    <button type="button" role="radio" aria-checked={checked} disabled={disabled} onClick={onPick}>
      <span className="cz-rl">
        {label}
        {sub && <small>{sub}</small>}
      </span>
      {checked && <span aria-hidden="true">✓</span>}
    </button>
  );
}
