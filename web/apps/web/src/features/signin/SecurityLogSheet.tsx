import { useEffect, useState } from "react";
import { securityEntryDetail, securityEntryText, timeAgo } from "@cadenza/app-state";
import type { SecurityEntry } from "@cadenza/app-transport/api";
import { useServices } from "../../app/services.tsx";
import { ErrorText } from "../../components/ErrorText.tsx";

/** The security log: sign-ins, failures, setting changes and detected token reuse, newest first. */
export function SecurityLogSheet({ onClose }: { onClose: () => void }) {
  const { client } = useServices();
  const [entries, setEntries] = useState<SecurityEntry[] | null>(null);
  const [error, setError] = useState<unknown>(null);
  useEffect(() => {
    client.call("security-log").then((r) => setEntries(r.entries), setError);
  }, [client]);
  return (
    <div className="sheet" role="dialog" aria-modal="true" aria-labelledby="seclog-title">
      <div className="sheet-body">
        <h2 id="seclog-title">Security log</h2>
        <ErrorText error={error} />
        {entries?.length === 0 && <p className="small muted">Nothing yet.</p>}
        <ul className="cell-g" aria-label="Security log">
          {(entries ?? []).map((e) => (
            <li key={e.id} className={`cell${e.kind === "token_reuse" || e.kind === "signin_failed" ? " warn" : ""}`}>
              <span className="tx">
                {securityEntryText(e)}
                <small>{securityEntryDetail(e)}</small>
              </span>
              <small className="mono muted">{timeAgo(e.at)}</small>
            </li>
          ))}
        </ul>
        <div className="row">
          <span className="spacer" />
          <button onClick={onClose}>Close</button>
        </div>
      </div>
    </div>
  );
}
