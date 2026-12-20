import { useState } from "react";
import { machineLine, machineOnline, sessionsOn, type SettingsState, type SettingsStore } from "@cadenza/app-state";
import { Icon } from "@cadenza/ui-web";
import { MachineDialog } from "./MachineDialog.tsx";
import type { Say } from "./Notice.tsx";
import { PairDialog } from "./PairDialog.tsx";

/** Settings → Clients → CLIs: each paired CLI's computer opens its sessions; Pair a CLI adds one. */
export function MachinesSection({
  store,
  state,
  say,
  pairing,
  setPairing,
}: {
  store: SettingsStore;
  state: SettingsState;
  say: Say;
  pairing: boolean;
  setPairing: (on: boolean) => void;
}) {
  const [openId, setOpenId] = useState<string | null>(null);
  const open = state.machines.find((m) => m.id === openId);
  return (
    <section className="set-section" aria-labelledby="set-machines">
      <h3 id="set-machines" className="set-lbl">
        CLIs
      </h3>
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
        {state.loaded && state.machines.length === 0 && (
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
      {open && <MachineDialog machine={open} store={store} state={state} say={say} onClose={() => setOpenId(null)} />}
      {pairing && <PairDialog store={store} say={say} onClose={() => setPairing(false)} />}
    </section>
  );
}
