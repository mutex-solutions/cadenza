import { useState } from "react";
import { timeAgo } from "@cadenza/app-state";
import type { Report } from "@cadenza/app-transport/api";
import { Button, Confirm, ErrorText, useAction } from "@cadenza/ui-web";
import { apiUrl } from "../../app/config.ts";

const REASONS: Record<string, string> = {
  copyright: "Copyright (takedown notice)",
  malware: "Malware",
  phishing: "Phishing",
  illegal: "Illegal content",
  harassment: "Harassment",
  other: "Something else",
};

const STATUSES: Record<string, string> = {
  received: "waiting for you",
  disabled: "taken down",
  countered: "taken down, counter-notice received",
};

/** The statuses that still need a decision: waiting, or down and able to come back. */
export const PENDING = new Set(Object.keys(STATUSES));

/** One content report waiting for a decision: what, who, and the actions its status allows. */
export function ContentReportRow({ report: r, decide }: { report: Report; decide: (id: string, action: string) => Promise<void> }) {
  const [confirming, setConfirming] = useState<"disable" | "uphold" | null>(null);
  const act = useAction((action: string) => decide(r.id, action));
  return (
    <li className="set-cell set-request">
      <span className="set-tx">
        <span className="set-ink">{REASONS[r.reason] ?? REASONS.other}</span>
        <small>
          <a href={apiUrl() + r.path} target="_blank" rel="noopener noreferrer">
            {r.path}
          </a>
          {` · ${STATUSES[r.status] ?? r.status} · ${timeAgo(r.created_at)}`}
        </small>
        <small>
          From {r.name}, <a href={`mailto:${r.email}`}>{r.email}</a>
        </small>
        {r.details && <pre className="set-box snapshot">{r.details}</pre>}
        {r.counter && (
          <small>
            Counter-notice from {r.counter.name}; it can be restored from {new Date(r.counter.restore_after).toLocaleDateString()}. “
            {r.counter.details}”
          </small>
        )}
      </span>
      <span className="set-actions">
        {r.status === "received" ? (
          <>
            <Button small busy={act.busy} onClick={() => void act.run("reject")}>
              Nothing to take down
            </Button>
            <Button small variant="danger" disabled={act.busy} onClick={() => setConfirming("disable")}>
              Take down
            </Button>
          </>
        ) : (
          <>
            <Button small busy={act.busy} onClick={() => void act.run("restore")}>
              Restore
            </Button>
            <Button small variant="danger" disabled={act.busy} onClick={() => setConfirming("uphold")}>
              Keep down for good
            </Button>
          </>
        )}
      </span>
      <ErrorText error={act.error} />
      {confirming === "disable" && (
        <Confirm
          title="Take it down?"
          confirmLabel="Take down"
          danger
          onClose={() => setConfirming(null)}
          onConfirm={() => decide(r.id, "disable")}
        >
          <p>{r.path} and everything under it stop being reachable until you restore it.</p>
        </Confirm>
      )}
      {confirming === "uphold" && (
        <Confirm
          title="Keep it down for good?"
          confirmLabel="Keep down for good"
          danger
          onClose={() => setConfirming(null)}
          onConfirm={() => decide(r.id, "uphold")}
        >
          <p>{r.path} stays down, and a counter-notice can no longer bring it back.</p>
        </Confirm>
      )}
    </li>
  );
}
