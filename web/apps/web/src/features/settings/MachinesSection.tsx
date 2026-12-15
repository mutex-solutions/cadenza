import { useState } from "react";
import { machineLine, sessionsOn, type SettingsState, type SettingsStore } from "@cadenza/app-state";
import { MachineDialog } from "./MachineDialog.tsx";
import type { Say } from "./Notice.tsx";
import { PairDialog } from "./PairDialog.tsx";

/** Settings → Machines: each paired machine opens its sessions; Pair a machine adds one. */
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
      <h2 id="set-machines" className="set-lbl">
        Machines
      </h2>
      <ul className="set-cells">
        {state.machines.map((m) => (
          <li key={m.id}>
            <button type="button" className="set-cell set-open" onClick={() => setOpenId(m.id)}>
              <span className="set-tx">
                <span className="mono set-ink">{m.name}</span>
                <small>{machineLine(m, sessionsOn(m.id, state.sessions).length)}</small>
              </span>
              <span aria-hidden="true">›</span>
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
            + Pair a machine
          </button>
        </li>
      </ul>
      {open && <MachineDialog machine={open} store={store} state={state} say={say} onClose={() => setOpenId(null)} />}
      {pairing && <PairDialog store={store} say={say} onClose={() => setPairing(false)} />}
    </section>
  );
}
