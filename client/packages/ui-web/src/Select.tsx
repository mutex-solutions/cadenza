import { useId, type ReactNode, type SelectHTMLAttributes } from "react";

interface SelectOption {
  value: string;
  label: string;
}

export interface SelectProps extends Omit<SelectHTMLAttributes<HTMLSelectElement>, "className" | "onChange"> {
  /** Shown above it; when `hideLabel`, read only by screen readers. */
  label: ReactNode;
  hideLabel?: boolean;
  options: SelectOption[];
  value: string;
  onChange: (value: string) => void;
}

/** A choice from a short list: the browser's own picker (a sheet on phones), drawn like a field. */
export function Select({ label, hideLabel, options, value, onChange, id, ...rest }: SelectProps) {
  const auto = useId();
  const sid = id ?? auto;
  return (
    <div className="fld">
      <label htmlFor={sid} className={hideLabel ? "sr-only" : undefined}>
        {label}
      </label>
      <select id={sid} className="select" value={value} onChange={(e) => onChange(e.target.value)} {...rest}>
        {options.map((o) => (
          <option key={o.value} value={o.value}>
            {o.label}
          </option>
        ))}
      </select>
    </div>
  );
}
