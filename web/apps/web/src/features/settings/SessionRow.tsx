import { agentLabel, sessionLine, sessionLabel, type Session, type SettingsStore } from "@cadenza/core";
import { ErrorText } from "../../components/ErrorText.tsx";
import { useAction } from "../../lib/useAsync.ts";
import type { Say } from "./Notice.tsx";

/** One live agent session; revoking stops its key without removing the machine. */
export function SessionRow({ session: s, store, say }: { session: Session; store: SettingsStore; say: Say }) {
  const name = sessionLabel(s);
  const revoke = useAction(async () => {
    await store.revokeSession(s.id);
    say(`Revoked ${agentLabel(s.agent)}. Copies it already downloaded stay on ${s.machine}`);
  });
  return (
    <li className="set-cell">
      <span className="set-tx">
        <span className="set-ink" title={s.repo || s.cwd}>
          {name}
        </span>
        <small>{sessionLine(s)}</small>
        <ErrorText error={revoke.error} />
      </span>
      <button type="button" className="set-link bad" disabled={revoke.busy} onClick={() => void revoke.run()} aria-label={`Revoke ${name}`}>
        Revoke
      </button>
    </li>
  );
}
