/** The Filter ▾ menu's choices, split out so they load when the menu first opens. */
import type { ReactNode } from "react";
import {
  ACCESS_OPTIONS,
  agentMark,
  agentOptions,
  ALSO_OPTIONS,
  knowsAgents,
  NO_FILTERS,
  toggleAlso,
  turnedOff,
  WHO_OPTIONS,
  type LibraryFilters,
} from "@cadenza/app-state";
import { chooseWho, type LibraryState } from "@cadenza/app-state/web";
import { S } from "@cadenza/strings";
import { MenuItem } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { useSources } from "../sources/useSources.ts";
import { Mark } from "./RowText.tsx";

function Group({ name, children }: { name: string; children: ReactNode }) {
  return (
    <div role="group" aria-label={name}>
      <div className="lbl">{name}</div>
      {children}
    </div>
  );
}

export default function FilterMenuBody({ state, say }: { state: LibraryState; say: (off: string) => void }) {
  const { library } = useServices();
  const { sources } = useSources();
  const f = state.filters;
  const counts = [state.counts, ...sources];
  const machines = (state.counts?.clients ?? []).filter((m) => m.key.startsWith("m:"));
  const set = (choose: (f: LibraryFilters) => LibraryFilters) => {
    say(turnedOff(f, choose(f)));
    library.setFilters(choose);
  };
  const switches = (options: typeof ALSO_OPTIONS) =>
    options.map((a) => (
      <MenuItem key={a.id} multi checked={f.also.includes(a.id)} hint={a.hint} onSelect={() => set((x) => toggleAlso(x, a.id))}>
        {a.label}
      </MenuItem>
    ));
  return (
    <>
      <Group name={S.libraryLater.who}>
        {WHO_OPTIONS.map((w) => (
          <MenuItem
            key={w.id}
            checked={!f.agent && f.who === w.id}
            // Yours is on no computer.
            onSelect={() => set((x) => ({ ...chooseWho(x, w.id), ...(w.id === "yours" && { machine: "" }) }))}
          >
            {w.label}
          </MenuItem>
        ))}
        {agentOptions(counts, f.agent).map((a) => (
          <MenuItem
            key={a.id}
            inner={{ label: S.libraryLater.agent(a.label) }}
            icon={<Mark of={agentMark(a.id)} />}
            checked={f.agent === a.id}
            onSelect={() => set((x) => chooseWho(x, "all", a.id))}
          >
            {a.label}
          </MenuItem>
        ))}
      </Group>
      <Group name={S.libraryLater.access}>
        {switches(ACCESS_OPTIONS.filter((a) => a.id !== "only_you" || knowsAgents(counts) || f.also.includes(a.id)))}
      </Group>
      {machines.length > 0 && (
        <Group name={S.libraryLater.where}>
          <MenuItem checked={!f.machine} onSelect={() => set((x) => ({ ...x, machine: "" }))}>
            {S.libraryLater.all}
          </MenuItem>
          {machines.map((m) => (
            <MenuItem key={m.key} checked={f.machine === m.key.slice(2)} onSelect={() => set((x) => ({ ...x, machine: m.key.slice(2) }))}>
              {m.name ?? m.key.slice(2)}
            </MenuItem>
          ))}
        </Group>
      )}
      <Group name={S.libraryLater.also}>{switches(ALSO_OPTIONS)}</Group>
      <hr />
      <MenuItem onSelect={() => set((x) => ({ ...NO_FILTERS, q: x.q, need: x.need, star: x.star }))}>{S.libraryLater.clear}</MenuItem>
    </>
  );
}
