import { useCallback, useEffect, useRef, useState } from "react";
import type { Report, ReportList } from "@cadenza/app-transport/api";
import { Button, ErrorText, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { ContentReportRow, PENDING } from "./ContentReportRow.tsx";

const DONE: Record<string, string> = {
  disable: "Taken down",
  reject: "Report rejected",
  restore: "Restored",
  uphold: "Kept down for good",
  reopen: "Counter-notice set aside",
};

/** How many reports one request asks for. */
const PAGE = 50;

/** The reports in `from`, then those of `more` that aren't among them: a decision meanwhile can move one to a later page. */
function joined(from: Report[], more: Report[]): Report[] {
  const have = new Set(from.map((r) => r.id));
  return [...from, ...more.filter((r) => !have.has(r.id))];
}

/** Admin → Content reports: takedown notices and abuse reports from the public form at /report, and the decision on each. */
export function ContentReports() {
  const { client } = useServices();
  const [list, setList] = useState<ReportList | null>(null);
  const [error, setError] = useState<unknown>(null);
  const [done, setDone] = useState("");
  // How many are on the page, so that a decision reads as many again.
  const wanted = useRef(PAGE);
  const load = useCallback(async () => {
    setError(null);
    try {
      const all = await client.call("reports", { query: { limit: PAGE } });
      while (all.next && all.reports.length < wanted.current) {
        const page = await client.call("reports", { query: { limit: PAGE, cursor: all.next } });
        all.reports = joined(all.reports, page.reports);
        all.next = page.next;
      }
      setList(all);
    } catch (e) {
      setList(null);
      setError(e);
    }
  }, [client]);
  useEffect(() => void load(), [load]);
  const more = useAction(async () => {
    if (!list?.next) return;
    const page = await client.call("reports", { query: { limit: PAGE, cursor: list.next } });
    const reports = joined(list.reports, page.reports);
    wanted.current = reports.length;
    setList({ ...list, reports, next: page.next });
  });
  const reports = list?.reports ?? [];
  const pending = reports.filter((r) => PENDING.has(r.status));
  const mine = pending.filter((r) => !r.own).length;
  const others = pending.length - mine;
  // Older servers send every report and no totals.
  const waiting = list?.pending ?? pending.length;
  const decided = list?.decided ?? reports.length - pending.length;
  // The reports to decide come first, so the rest of the pages has more of them only while some are missing here.
  const missing = !!list?.next && pending.length < waiting;
  const toDecide = missing ? `${waiting} to decide` : `${mine || "None"} to decide${others ? ` · ${others} for another admin` : ""}`;
  const decide = async (id: string, action: string) => {
    await client.call("report-decide", { params: { id }, body: { action } });
    setDone(DONE[action] ?? "Decided");
    void load();
  };
  return (
    <section className="set-section" aria-labelledby="content-reports-title">
      <h2 id="content-reports-title" className="set-lbl">
        Content reports
      </h2>
      <ul className="set-cells" aria-label="Content reports to decide">
        <li className="set-cell">
          <span className="set-tx">
            {error ? "Couldn't load reports" : list === null ? "Loading…" : `${toDecide}${decided ? ` · ${decided} decided` : ""}`}
            <small>Sent by anyone through the report form. Nothing is taken down until you decide.</small>
          </span>
        </li>
        {pending.map((r) => (
          <ContentReportRow key={r.id} report={r} decide={decide} />
        ))}
        {missing && (
          <li className="set-cell">
            <Button small busy={more.busy} onClick={() => void more.run()}>
              Show more
            </Button>
            <ErrorText error={more.error} />
          </li>
        )}
      </ul>
      {error ? <ErrorText error={error} onRetry={() => void load()} /> : null}
      {done && (
        <p className="set-note" role="status">
          {done}
        </p>
      )}
    </section>
  );
}
