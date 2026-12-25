import { useCallback, useEffect, useState } from "react";
import { firstName, timeAgo } from "@cadenza/app-state";
import type { ReportView as Report } from "@cadenza/app-transport/api";
import { Button, Confirm, ErrorText, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";

const DONE: Record<string, string> = {
  dismissed: "Report dismissed",
  removed: "Page removed",
  suspended: "Account suspended",
};

/** What became of the reported copy after the report; the snapshot is from before. */
const SINCE: Record<string, string> = {
  changed: "The sender changed this copy after the report. Below is what was reported.",
  gone: "This copy is no longer shared. Below is what was reported.",
};

/** One report, opened by the admin handling it: the snapshot and the three ways to close it. */
export function ReportView({ id, onClosed }: { id: string; onClosed: (message: string) => void }) {
  const { client } = useServices();
  const [report, setReport] = useState<Report | null>(null);
  const [openError, setOpenError] = useState<unknown>(null);
  const [confirming, setConfirming] = useState<"removed" | "suspended" | null>(null);
  const load = useCallback(() => {
    setOpenError(null);
    client.call("account-report", { params: { id } }).then(setReport, setOpenError);
  }, [client, id]);
  useEffect(load, [load]);
  const resolve = async (action: string) => {
    await client.call("account-report-resolve", { params: { id }, body: { action } });
    onClosed(DONE[action] ?? "Report closed");
  };
  const dismiss = useAction(() => resolve("dismissed"));
  if (!report) return <ErrorText error={openError} onRetry={load} />;
  const owner = report.account_name || "unknown";
  return (
    <div className="stack set-after-note" aria-label="Report">
      <small>
        {report.title}, reported by {report.reporter} {timeAgo(report.created_at)}. Owner: {owner}. You see only this snapshot, not their
        other content.
      </small>
      {report.reason && <small>“{report.reason}”</small>}
      {report.since && SINCE[report.since] && <small role="status">{SINCE[report.since]}</small>}
      <pre className="set-box snapshot">{report.snapshot}</pre>
      {report.status === "open" && (
        <div className="btn-row">
          <Button small busy={dismiss.busy} onClick={() => void dismiss.run()}>
            Dismiss
          </Button>
          <Button small disabled={dismiss.busy} onClick={() => setConfirming("removed")}>
            Remove the page
          </Button>
          <Button small variant="danger" disabled={dismiss.busy} onClick={() => setConfirming("suspended")}>
            Suspend {firstName(owner)}
          </Button>
        </div>
      )}
      <ErrorText error={dismiss.error} />
      {confirming === "removed" && (
        <Confirm
          title="Remove the page?"
          confirmLabel="Remove the page"
          danger
          onClose={() => setConfirming(null)}
          onConfirm={() => resolve("removed")}
        >
          <p>“{report.title}” stops being reachable. This cannot be undone. A copy someone already saved to their library stays there.</p>
        </Confirm>
      )}
      {confirming === "suspended" && (
        <Confirm
          title={`Suspend ${firstName(owner)}?`}
          confirmLabel={`Suspend ${firstName(owner)}`}
          danger
          onClose={() => setConfirming(null)}
          onConfirm={() => resolve("suspended")}
        >
          <p>{firstName(owner)}&apos;s account is suspended and their pages stop being reachable.</p>
        </Confirm>
      )}
    </div>
  );
}
