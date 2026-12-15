import { useEffect, useState } from "react";
import { firstName, timeAgo } from "@cadenza/app-state";
import type { ReportView as Report } from "@cadenza/app-transport/api";
import { useServices } from "../../app/services.tsx";
import { ErrorText } from "../../components/ErrorText.tsx";
import { useAction } from "../../lib/useAsync.ts";

const DONE: Record<string, string> = {
  dismissed: "Report dismissed",
  removed: "Page removed",
  suspended: "Account suspended",
};

/** One report, opened by the admin handling it: the snapshot and the three ways to close it. */
export function ReportView({ id, onClosed }: { id: string; onClosed: (message: string) => void }) {
  const { client } = useServices();
  const [report, setReport] = useState<Report | null>(null);
  const open = useAction(async () => setReport(await client.call("account-report", { params: { id } })));
  const { run } = open;
  useEffect(() => {
    void run();
  }, [run]);
  const resolve = useAction(async (action: string) => {
    await client.call("account-report-resolve", { params: { id }, body: { action } });
    onClosed(DONE[action] ?? "Report closed");
  });
  if (!report) return <ErrorText error={open.error} />;
  const owner = report.account_name || "unknown";
  return (
    <div className="stack" aria-label="Report">
      <p className="small">
        {report.title}, reported by {report.reporter} {timeAgo(report.created_at)}. Owner: {owner}. You see only this snapshot, not their
        other content.
      </p>
      {report.reason && <p className="small muted">“{report.reason}”</p>}
      <pre className="notice snapshot">{report.snapshot}</pre>
      {report.status === "open" && (
        <div className="row">
          <button disabled={resolve.busy} onClick={() => void resolve.run("dismissed")}>
            Dismiss
          </button>
          <button disabled={resolve.busy} onClick={() => void resolve.run("removed")}>
            Remove the page
          </button>
          <button className="bad" disabled={resolve.busy} onClick={() => void resolve.run("suspended")}>
            Suspend {firstName(owner)}
          </button>
        </div>
      )}
      <ErrorText error={resolve.error} />
    </div>
  );
}
