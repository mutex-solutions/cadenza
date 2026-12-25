import { useState } from "react";
import { muteFor, sessionsOn, type SettingsState, type SettingsStore } from "@cadenza/app-state";
import type { Machine } from "@cadenza/app-transport/api";
import { ErrorText, useAction, useOpeningClick } from "@cadenza/ui-web";
import { Dialog } from "./Dialog.tsx";
import { MuteMachine } from "./MuteMachine.tsx";
import type { Say } from "./Notice.tsx";
import { RenameMachine } from "./RenameMachine.tsx";
import { SessionRow } from "./SessionRow.tsx";

interface Props {
  machine: Machine;
  store: SettingsStore;
  state: SettingsState;
  say: Say;
  onClose: () => void;
}

/** One machine: its agent sessions with Revoke, rename, mute its requests, and remove it. */
export function MachineDialog({ machine: m, store, state, say, onClose }: Props) {
  const [confirming, setConfirming] = useState(false);
  useOpeningClick(confirming); // the question takes the place of its button
  const sessions = sessionsOn(m.id, state.sessions);
  const remove = useAction(async () => {
    await store.removeMachine(m.id);
    say(`Removed ${m.name}. Its agents lost access to everything you shared`);
    onClose();
  });
  return (
    <Dialog title={<span className="mono">{m.name}</span>} onClose={onClose}>
      <RenameMachine machine={m} store={store} say={say} />
      <h3 className="set-lbl">Agent sessions</h3>
      <ul className="set-cells">
        {sessions.map((s) => (
          <SessionRow key={s.id} session={s} store={store} say={say} />
        ))}
        {sessions.length === 0 && (
          <li className="set-cell">
            <span className="set-tx">
              <small>No live sessions.</small>
            </span>
          </li>
        )}
      </ul>
      <p className="set-never">
        Revoking signs the session out and removes any access you gave it. Its artifacts stay in your library, and public copies on other
        sources stay public.
      </p>
      <MuteMachine machine={m} mute={muteFor("machine", m.id, state.mutes)} store={store} say={say} />
      {confirming ? (
        <div className="set-confirm" role="group" aria-label={`Remove ${m.name}`}>
          <p>Remove {m.name}? Its keys stop working at once and its open requests close. What it showed stays.</p>
          <button className="btn sm" type="button" onClick={() => setConfirming(false)}>
            Cancel
          </button>
          <button type="button" className="btn sm ghost-danger" disabled={remove.busy} onClick={() => void remove.run()}>
            Remove
          </button>
        </div>
      ) : (
        <button type="button" className="bad block" onClick={() => setConfirming(true)}>
          Remove {m.name}
        </button>
      )}
      <ErrorText error={remove.error} />
    </Dialog>
  );
}
