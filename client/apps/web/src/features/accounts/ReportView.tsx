import { useCallback, useEffect, useState } from "react";
import { momentText, timeAgo } from "@cadenza/app-state";
import { firstName } from "@cadenza/app-state/web";
import type { ReportView as Report } from "@cadenza/app-transport/api";
import { Button, Confirm, ErrorText, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";

const DONE: Record<string, string> = {
  dismissed: "Report dismissed",
  removed: "Page removed",
  suspended: "Account suspended",
};

/** What became of the reported copy since; a server that doesn't say shows nothing. */
function CopySince({ report }: { report: Report }) {
  switch (report.copy_state) {
    case "same":
      return <small>The copy is still as it was reported.</small>;
    case "gone":
      return <small>The copy is gone: it was taken back or removed since the report.</small>;
    case "changed":
      if (report.copy_now === report.snapshot)
        return (
          <small>The sender updated the copy after the report. This text is the same, but its files or templates may be different.</small>
        );
      return (
        <>
          <small>The sender changed the copy after the report. The text above is what was reported. This is the copy now:</small>
          <pre className="set-box snapshot">{report.copy_now}</pre>
        </>
      );
  }
  return null;
}

/** One report, opened by the admin handling it: the snapshot, what became of the copy since, and the three ways to close it. */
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
        {report.title}, reported by {report.reporter} {timeAgo(report.created_at)}. Owner: {owner}. You see only{" "}
        {report.copy_now ? "this copy" : "this snapshot"}, not their other content.
      </small>
      {report.reason && <small>“{report.reason}”</small>}
      <pre className="set-box snapshot">{report.snapshot}</pre>
      {report.shown_at ? (
        <small>
          The copy held this since {momentText(report.shown_at)}.
          {report.seen_version ? ` The reporter had version ${report.seen_version} open.` : ""}
        </small>
      ) : null}
      <CopySince report={report} />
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
