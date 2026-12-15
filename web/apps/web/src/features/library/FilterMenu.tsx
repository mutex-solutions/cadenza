import { ALSO_OPTIONS, menuFilterCount, NO_FILTERS, toggleAlso, WHO_OPTIONS, type LibraryState } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { Menu, MenuItem } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { Icon } from "../../components/Icon.tsx";

export interface FilterMenuProps {
  state: LibraryState;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  /** The sidebar shows the icon only. */
  compact: boolean;
}

/** Filter ▾ (R91): Who, Where and Also. Choices apply at once and the menu stays open. */
export function FilterMenu({ state, open, onOpenChange, compact }: FilterMenuProps) {
  const { library } = useServices();
  const f = state.filters;
  const n = menuFilterCount(f);
  const machines = (state.counts?.machines ?? []).filter((m) => m.key.startsWith("m:"));
  const set = library.setFilters.bind(library);
  return (
    <Menu
      label={n ? `${S.library.filter}, ${n} set` : S.library.filter}
      title={`${S.library.filter} · f`}
      buttonClass={`chip fbtn${n ? " on" : ""}`}
      open={open}
      onOpenChange={onOpenChange}
      button={
        <>
          <Icon name="funnel" size={14} />
          {!compact && <span>{S.library.filter}</span>}
          {n > 0 && <span className="n">{n}</span>}
          {!compact && <Icon name="down" size={12} />}
        </>
      }
    >
      {() => (
        <>
          <div className="lbl">{S.library.who}</div>
          {WHO_OPTIONS.map((w) => (
            <MenuItem key={w.id} checked={f.who === w.id} onSelect={() => set((x) => ({ ...x, who: w.id }))}>
              {w.label}
            </MenuItem>
          ))}
          {machines.length > 0 && (
            <>
              <div className="lbl">{S.library.where}</div>
              <MenuItem checked={!f.machine} onSelect={() => set((x) => ({ ...x, machine: "" }))}>
                {S.library.all}
              </MenuItem>
              {machines.map((m) => (
                <MenuItem
                  key={m.key}
                  checked={f.machine === m.key.slice(2)}
                  onSelect={() => set((x) => ({ ...x, machine: m.key.slice(2) }))}
                >
                  {m.name ?? m.key.slice(2)}
                </MenuItem>
              ))}
            </>
          )}
          <div className="lbl">{S.library.also}</div>
          {ALSO_OPTIONS.map((a) => (
            <MenuItem key={a.id} multi checked={f.also.includes(a.id)} hint={a.hint} onSelect={() => set((x) => toggleAlso(x, a.id))}>
              {a.label}
            </MenuItem>
          ))}
          <hr />
          <MenuItem onSelect={() => set((x) => ({ ...NO_FILTERS, q: x.q, need: x.need, star: x.star }))}>{S.library.clear}</MenuItem>
        </>
      )}
    </Menu>
  );
}
