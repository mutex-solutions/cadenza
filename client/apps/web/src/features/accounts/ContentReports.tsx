import { useCallback, useEffect, useRef, useState } from "react";
import type { Report } from "@cadenza/app-transport/api";
import { ErrorText } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { ContentReportRow, PENDING } from "./ContentReportRow.tsx";

const DONE: Record<string, string> = {
  disable: "Taken down",
  reject: "Report rejected",
  restore: "Restored",
  uphold: "Kept down for good",
};

/**
 * Settings → Content reports, for admins: takedown notices and abuse reports
 * sent through the public form at /report, and the decision on each. The
 * new-report email links here (/settings/reports).
 */
export function ContentReports() {
  const { client } = useServices();
  const [reports, setReports] = useState<Report[] | null>(null);
  const [error, setError] = useState<unknown>(null);
  const [done, setDone] = useState("");
  const load = useCallback(() => {
    setError(null);
    client.call("reports").then(
      (r) => setReports(r.reports),
      (e: unknown) => {
        setReports(null);
        setError(e);
      },
    );
  }, [client]);
  useEffect(load, [load]);
  // Settings scrolls to /settings/<section> on open, before this admin-only
  // panel exists (it waits for the account), so the email's link scrolls here.
  const section = useRef<HTMLElement>(null);
  useEffect(() => {
    if (window.location.pathname.replace(/\/+$/, "") === "/settings/reports") section.current?.scrollIntoView?.({ block: "start" });
  }, []);
  const pending = (reports ?? []).filter((r) => PENDING.has(r.status));
  const decided = (reports ?? []).length - pending.length;
  const decide = async (id: string, action: string) => {
    await client.call("report-decide", { params: { id }, body: { action } });
    setDone(DONE[action] ?? "Decided");
    load();
  };
  return (
    <section ref={section} className="set-section" id="set-reports" aria-labelledby="content-reports-title">
      <h2 id="content-reports-title" className="set-lbl">
        Content reports
      </h2>
      <ul className="set-cells" aria-label="Content reports to decide">
        <li className="set-cell">
          <span className="set-tx">
            {error
              ? "Couldn't load reports"
              : reports === null
                ? "Loading…"
                : `${pending.length ? `${pending.length} to decide` : "None to decide"}${decided ? ` · ${decided} decided` : ""}`}
            <small>Sent by anyone through the report form. Nothing is taken down until you decide.</small>
          </span>
        </li>
        {pending.map((r) => (
          <ContentReportRow key={r.id} report={r} decide={decide} />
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
