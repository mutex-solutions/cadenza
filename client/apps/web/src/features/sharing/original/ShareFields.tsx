/** The fields Change has for people and links: the role, until when, for one person, and the link's name. */
import { MAX_PAGE_NAME, PAGE_ENDS, roleLabel, type PageDays, type ShareChoices, type ShareRole } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { Segmented, SwitchRow, TextField } from "@cadenza/ui-web";

const W = S.shareOriginal;
const ENDS = PAGE_ENDS.map(({ days, label }) => ({ value: String(days), label }));
const ROLES = (["view", "edit"] as const).map((value) => ({ value, label: roleLabel(value) }));

export function RoleField({
  label,
  role,
  busy,
  onChange,
}: {
  label: string;
  role: string;
  busy?: boolean;
  onChange: (role: ShareRole) => void;
}) {
  return (
    <div className="fld">
      <span className="fld-l">{label}</span>
      <Segmented label={label} options={ROLES} value={role === "edit" ? "edit" : "view"} busy={busy} onChange={onChange} />
      <p className="fld-h">{role === "edit" ? W.editHint : W.viewHint}</p>
    </div>
  );
}

/** endNow: the end a link has already; it stays while no other is chosen (days undefined). */
export function UntilField({
  days,
  endNow,
  onChange,
  disabled,
  showHint = true,
}: {
  days?: PageDays;
  endNow?: string;
  onChange: (days: PageDays) => void;
  disabled?: boolean;
  showHint?: boolean;
}) {
  return (
    <div className="fld">
      <span className="fld-l">{W.until}</span>
      <Segmented
        label={W.until}
        options={ENDS}
        disabled={disabled}
        value={days === undefined ? "" : String(days)}
        onChange={(v) => onChange(Number(v) as PageDays)}
      />
      {showHint && <p className="fld-h">{days === undefined ? `${endNow}.` : days ? W.untilHint : W.neverHint}</p>}
    </div>
  );
}

export function LinkNameField({ value, onChange }: { value: string; onChange: (name: string) => void }) {
  return (
    <TextField label={W.linkName} value={value} maxLength={MAX_PAGE_NAME} autoComplete="off" onChange={(e) => onChange(e.target.value)} />
  );
}

/** Everything there is to choose for what is still to be given. */
export function ShareFields({ value, onChange }: { value: ShareChoices; onChange: (c: ShareChoices) => void }) {
  return (
    <>
      <RoleField label={W.they} role={value.role} onChange={(role) => onChange({ ...value, role })} />
      <UntilField days={value.days} onChange={(days) => onChange({ ...value, days })} />
      <div className="cell-g">
        <SwitchRow
          label={W.onePerson}
          hint={W.onePersonHint}
          on={value.onePerson}
          onToggle={() => onChange({ ...value, onePerson: !value.onePerson })}
        />
      </div>
      <LinkNameField value={value.name} onChange={(name) => onChange({ ...value, name })} />
    </>
  );
}
