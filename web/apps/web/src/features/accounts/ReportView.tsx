import { useCallback, useEffect, useState } from "react";
import { firstName, timeAgo } from "@cadenza/app-state";
import type { ReportView as Report } from "@cadenza/app-transport/api";
import { Confirm, ErrorText, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";

const DONE: Record<string, string> = {
  dismissed: "Report dismissed",
  removed: "Page removed",
  suspended: "Account suspended",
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
    <div className="stack" aria-label="Report">
      <p className="small">
        {report.title}, reported by {report.reporter} {timeAgo(report.created_at)}. Owner: {owner}. You see only this snapshot, not their
        other content.
      </p>
      {report.reason && <p className="small muted">“{report.reason}”</p>}
      <pre className="notice snapshot">{report.snapshot}</pre>
      {report.status === "open" && (
        <div className="row">
          <button disabled={dismiss.busy} onClick={() => void dismiss.run()}>
            Dismiss
          </button>
          <button disabled={dismiss.busy} onClick={() => setConfirming("removed")}>
            Remove the page
          </button>
          <button className="bad" disabled={dismiss.busy} onClick={() => setConfirming("suspended")}>
            Suspend {firstName(owner)}
          </button>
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
          <p>“{report.title}” stops being reachable. This cannot be undone.</p>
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
