import { useState } from "react";
import { machineLine, machineOnline, sessionsOn, type SettingsState, type SettingsStore } from "@cadenza/app-state";
import { Icon } from "@cadenza/ui-web";
import { MachineDialog } from "./MachineDialog.tsx";
import type { Say } from "./Notice.tsx";
import { PairDialog } from "./PairDialog.tsx";

/** Settings → Devices → CLIs: each paired CLI's computer opens its sessions; Pair a CLI adds one. */
export function MachinesSection({
  store,
  state,
  local,
  say,
  pairing,
  setPairing,
}: {
  store: SettingsStore;
  state: SettingsState;
  local: boolean;
  say: Say;
  pairing: boolean;
  setPairing: (on: boolean) => void;
}) {
  const [openId, setOpenId] = useState<string | null>(null);
  const open = state.machines.find((m) => m.id === openId);
  return (
    <section className="set-section" aria-labelledby="set-machines">
      <h2 id="set-machines" className="set-lbl">
        CLIs
      </h2>
      <ul className="set-cells">
        {state.machines.map((m) => (
          <li key={m.id}>
            <button type="button" className="set-cell set-open" onClick={() => setOpenId(m.id)}>
              <span className={`set-dot${machineOnline(m) ? "" : " off"}`} aria-hidden="true" />
              <span className="set-tx">
                <span className="mono set-ink">{m.name}</span>
                <small>{machineLine(m, sessionsOn(m.id, state.sessions).length)}</small>
              </span>
              <span className="set-chev" aria-hidden="true">
                <Icon name="chev" size={18} />
              </span>
            </button>
          </li>
        ))}
        {state.loaded && !state.error && state.machines.length === 0 && (
          <li className="set-cell">
            <span className="set-tx">
              <small>None paired yet.</small>
            </span>
          </li>
        )}
        <li>
          <button type="button" className="set-cell set-add" onClick={() => setPairing(true)}>
            <Icon name="plus" size={18} />
            Pair a CLI
          </button>
        </li>
      </ul>
      {open && <MachineDialog machine={open} store={store} state={state} local={local} say={say} onClose={() => setOpenId(null)} />}
      {pairing && <PairDialog store={store} say={say} onClose={() => closePairing(setPairing)} />}
    </section>
  );
}

/** Closes Pair a CLI and drops its link from the address, so a reload doesn't reopen it. */
function closePairing(setPairing: (open: boolean) => void) {
  setPairing(false);
  const url = new URL(window.location.href);
  if (url.searchParams.has("pair")) {
    url.searchParams.delete("pair");
    url.searchParams.delete("name");
    window.history.replaceState(window.history.state, "", url.pathname + url.search + url.hash);
  }
}
