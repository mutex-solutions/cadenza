import { useState } from "react";
import { agentLabel, sessionLine, sessionLabel, type SettingsStore } from "@cadenza/app-state";
import type { Session } from "@cadenza/app-transport/api";
import { ErrorText, useAction } from "@cadenza/ui-web";
import { Dialog } from "./Dialog.tsx";
import type { Say } from "./Notice.tsx";

/** One live agent session; revoking stops its key without removing the machine. */
export function SessionRow({ session: s, store, say }: { session: Session; store: SettingsStore; say: Say }) {
  const name = sessionLabel(s);
  const [confirming, setConfirming] = useState(false);
  const revoke = useAction(async () => {
    await store.revokeSession(s.id);
    say(`Revoked ${agentLabel(s.agent)}. Copies it already downloaded stay on ${s.machine}`);
    return true;
  });
  return (
    <li className="set-cell">
      <span className="set-tx">
        <span className="set-ink" title={s.repo || s.cwd}>
          {name}
        </span>
        <small>{sessionLine(s)}</small>
      </span>
      <button type="button" className="set-link bad" onClick={() => setConfirming(true)} aria-label={`Revoke ${name}`}>
        Revoke
      </button>
      {confirming && (
        <Dialog title={`Revoke ${name}?`} onClose={() => setConfirming(false)}>
          <p>
            Its key stops working at once and any access you gave it is removed. Its artifacts stay in your library, and copies on share
            hosts stay public.
          </p>
          <ErrorText error={revoke.error} />
          <div className="row">
            <button className="btn sm" type="button" onClick={() => setConfirming(false)}>
              Cancel
            </button>
            <button
              type="button"
              className="btn sm ghost-danger"
              disabled={revoke.busy}
              onClick={async () => {
                if (await revoke.run()) setConfirming(false);
              }}
            >
              Revoke
            </button>
          </div>
        </Dialog>
      )}
    </li>
  );
}
