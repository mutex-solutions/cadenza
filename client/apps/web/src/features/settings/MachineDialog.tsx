import { useState } from "react";
import { muteFor, sessionsOn, type SettingsState, type SettingsStore } from "@cadenza/app-state";
import type { Machine } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { ErrorText, useAction } from "@cadenza/ui-web";
import { Dialog } from "./Dialog.tsx";
import { MuteMachine } from "./MuteMachine.tsx";
import type { Say } from "./Notice.tsx";
import { RenameMachine } from "./RenameMachine.tsx";
import { SessionRow } from "./SessionRow.tsx";

interface Props {
  machine: Machine;
  store: SettingsStore;
  state: SettingsState;
  local: boolean;
  say: Say;
  onClose: () => void;
}

/** One machine: its agent sessions with Revoke, rename, mute its requests, and remove it. A device approved by code only mutes one it didn't pair. */
export function MachineDialog({ machine: m, store, state, local, say, onClose }: Props) {
  const [confirming, setConfirming] = useState(false);
  const sessions = sessionsOn(m.id, state.sessions);
  const remove = useAction(async () => {
    await store.removeMachine(m.id);
    say(`Removed ${m.name}. Its agents lost all access`);
    onClose();
  });
  return (
    <Dialog title={<span className="mono">{m.name}</span>} onClose={onClose}>
      {!m.end_refused && <RenameMachine machine={m} store={store} say={say} />}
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
        {m.end_refused
          ? local
            ? S.settings.removesOnlyOwn
            : S.settings.signsOutOnlyOwn
          : "Revoking signs the session out and removes any access you gave it. Its artifacts stay in your library, and public pages on other sources stay public."}
      </p>
      <MuteMachine machine={m} mute={muteFor("machine", m.id, state.mutes)} store={store} say={say} />
      {m.end_refused ? null : confirming ? (
        <div className="set-confirm" role="group" aria-label={`Remove ${m.name}`}>
          <p>
            Remove {m.name}? Its keys stop working right away and its open requests close. What its agents posted stays in your library.
          </p>
          <button className="btn sm" type="button" onClick={() => setConfirming(false)}>
            Cancel
          </button>
          <button type="button" className="btn sm ghost-danger" disabled={remove.busy} onClick={() => void remove.run()}>
            Remove
          </button>
        </div>
      ) : (
        <div>
          <button type="button" className="set-link bad" aria-label={`Remove ${m.name}`} onClick={() => setConfirming(true)}>
            Remove
          </button>
        </div>
      )}
      <ErrorText error={remove.error} />
    </Dialog>
  );
}
