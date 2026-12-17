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
    <section className="panel" aria-labelledby="reports-title">
      <h2 id="reports-title">Reports</h2>
      {error ? (
        <ErrorText error={error} onRetry={load} />
      ) : reports === null ? (
        <p className="small muted">Loading…</p>
      ) : (
        <p className="small muted">{open.length ? `${open.length} open` : "None open"}</p>
      )}
      {done && (
        <p className="small" role="status">
          {done}
        </p>
      )}
      <ul className="list" aria-label="Open reports">
        {open.map((r) => (
          <li key={r.id} className="stack">
            <div className="row">
              <span style={{ flex: 1, minWidth: 0 }}>
                <strong>{r.title}</strong>
                <span className="small muted">
                  {" "}
                  · {r.account_name}
                  {r.handled_by ? ` · handled by ${r.handled_by}` : ""}
                </span>
              </span>
              {openID !== r.id && (
                <button className="tool" onClick={() => setOpenID(r.id)}>
                  Open
                </button>
              )}
            </div>
            {openID === r.id && <ReportView id={r.id} onClosed={closed} />}
          </li>
        ))}
      </ul>
    </section>
  );
}
