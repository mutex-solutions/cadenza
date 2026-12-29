/** Which server something goes to or through. One that was chosen and is gone is asked about, with none taken instead. */
import { HOST_GONE } from "@cadenza/app-state";
import { Select } from "@cadenza/ui-web";

const NONE = "gone";

export function HostSelect({
  label,
  value,
  gone,
  options,
  disabled,
  onChange,
}: {
  label: string;
  value: string;
  gone: boolean;
  options: { value: string; label: string }[];
  disabled?: boolean;
  onChange: (hostId: string) => void;
}) {
  return (
    <>
      <Select
        label={label}
        value={gone ? NONE : value}
        onChange={onChange}
        options={gone ? [{ value: NONE, label: "Choose…" }, ...options] : options}
        disabled={disabled}
      />
      {gone && (
        <p className="error" role="alert">
          {HOST_GONE}
        </p>
      )}
    </>
  );
}
