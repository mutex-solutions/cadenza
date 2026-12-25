import { useCallback, useEffect, useState } from "react";
import type { ReportSummary } from "@cadenza/app-transport/api";
import { ErrorText } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { ReportView } from "./ReportView.tsx";

/** Settings → Reports, for admins: open reports, each opened one at a time. */
export function Reports() {
  const { client } = useServices();
  const [reports, setReports] = useState<ReportSummary[] | null>(null);
  const [error, setError] = useState<unknown>(null);
  const [openID, setOpenID] = useState<string | null>(null);
  const [done, setDone] = useState("");
  const load = useCallback(() => {
    setError(null);
    client.call("account-reports").then(
      (r) => setReports(r.reports),
      (e: unknown) => {
        setReports(null);
        setError(e);
      },
    );
  }, [client]);
  useEffect(load, [load]);
  const open = (reports ?? []).filter((r) => r.status === "open");
  const closed = (message: string) => {
    setOpenID(null);
    setDone(message);
    load();
  };
  return (
    <section className="set-section" aria-labelledby="reports-title">
      <h2 id="reports-title" className="set-lbl">
        Reports
      </h2>
      <ul className="set-cells" aria-label="Open reports">
        <li className="set-cell">
          <span className="set-tx">
            {error ? "Couldn't load reports" : reports === null ? "Loading…" : open.length ? `${open.length} open` : "None open"}
            <small>Reports people make about an account. You see only the reported copy, as it was and as it is now.</small>
          </span>
        </li>
        {open.map((r) => (
          <li key={r.id} className="set-cell set-request">
            <span className="set-tx">
              <span className="set-ink">{r.title}</span>
              <small>
                {r.account_name}
                {r.handled_by ? ` · handled by ${r.handled_by}` : ""}
              </small>
              {r.own && <small>This is about you, so another admin handles it. You can't see who sent it or what they wrote.</small>}
              {openID === r.id && <ReportView id={r.id} onClosed={closed} />}
            </span>
            {openID !== r.id && !r.own && (
              <button type="button" className="set-link" onClick={() => setOpenID(r.id)}>
                Open
              </button>
            )}
          </li>
        ))}
      </ul>
      {error ? <ErrorText error={error} onRetry={load} /> : null}
      {done && (
        <p className="set-note" role="status">
          {done}
        </p>
      )}
    </section>
  );
}
