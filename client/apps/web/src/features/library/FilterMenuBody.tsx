/** The Filter ▾ menu's choices, split out so they load when the menu first opens. */
import { ALSO_OPTIONS, NO_FILTERS, toggleAlso, WHO_OPTIONS } from "@cadenza/app-state";
import { type LibraryState } from "@cadenza/app-state/web";
import { S } from "@cadenza/strings";
import { MenuItem } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";

export default function FilterMenuBody({ state }: { state: LibraryState }) {
  const { library } = useServices();
  const f = state.filters;
  const machines = (state.counts?.clients ?? []).filter((m) => m.key.startsWith("m:"));
  const set = library.setFilters.bind(library);
  return (
    <>
      <div className="lbl">{S.libraryLater.who}</div>
      {WHO_OPTIONS.map((w) => (
        <MenuItem key={w.id} checked={f.who === w.id} onSelect={() => set((x) => ({ ...x, who: w.id }))}>
          {w.label}
        </MenuItem>
      ))}
      {machines.length > 0 && (
        <>
          <div className="lbl">{S.libraryLater.where}</div>
          <MenuItem checked={!f.machine} onSelect={() => set((x) => ({ ...x, machine: "" }))}>
            {S.libraryLater.all}
          </MenuItem>
          {machines.map((m) => (
            <MenuItem key={m.key} checked={f.machine === m.key.slice(2)} onSelect={() => set((x) => ({ ...x, machine: m.key.slice(2) }))}>
              {m.name ?? m.key.slice(2)}
            </MenuItem>
          ))}
        </>
      )}
      <div className="lbl">{S.libraryLater.also}</div>
      {ALSO_OPTIONS.map((a) => (
        <MenuItem key={a.id} multi checked={f.also.includes(a.id)} hint={a.hint} onSelect={() => set((x) => toggleAlso(x, a.id))}>
          {a.label}
        </MenuItem>
      ))}
      <hr />
      <MenuItem onSelect={() => set((x) => ({ ...NO_FILTERS, q: x.q, need: x.need, star: x.star }))}>{S.libraryLater.clear}</MenuItem>
    </>
  );
}
