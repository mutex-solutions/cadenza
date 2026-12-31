import { useState } from "react";
import { dayText, momentText, timeAgo } from "@cadenza/app-state";
import type { Report, ShownPage } from "@cadenza/app-transport/api";
import { Button, Confirm, ErrorText, useAction } from "@cadenza/ui-web";
import { apiUrl } from "../../app/config.ts";
import { useServices } from "../../app/services.tsx";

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

/** What the page showed when the report arrived: it can be another by now. Reports from older servers don't have it. */
function Shown({ id, page, personal }: { id: string; page: ShownPage; personal: boolean }) {
  const { client } = useServices();
  const [whole, setWhole] = useState<string | null>(null);
  const all = useAction(async () => setWhole((await client.call("report-view", { params: { id } })).shown?.summary ?? ""));
  const version = `version ${page.version} from ${momentText(page.at)}`;
  return (
    <>
      <small>
        {personal
          ? `A copy sent to a person, ${version}. Its title and text are not kept here.`
          : `Reported: “${page.title || "Untitled"}”, ${version}.`}
        {page.seen_version ? ` The reporter had version ${page.seen_version} open.` : ""}
      </small>
      {page.summary && (
        <pre className="set-box snapshot" aria-label="Text when it was reported">
          {whole ?? page.summary}
        </pre>
      )}
      {page.cut && whole === null && (
        <small>
          This is only the beginning.{" "}
          <Button variant="link" busy={all.busy} onClick={() => void all.run()}>
            Show all of it
          </Button>
        </small>
      )}
      <ErrorText error={all.error} />
    </>
  );
}

/** One content report waiting for a decision: what, who, and the actions its status allows. */
export function ContentReportRow({ report: r, decide }: { report: Report; decide: (id: string, action: string) => Promise<void> }) {
  const [confirming, setConfirming] = useState<"disable" | "uphold" | "reopen" | null>(null);
  const act = useAction((action: string) => decide(r.id, action));
  return (
    <li className="set-cell set-request">
      <span className="set-tx">
        <span className="set-ink">{REASONS[r.reason] ?? REASONS.other}</span>
        <small>
          <a href={apiUrl() + r.path} target="_blank" rel="noopener noreferrer">
            {r.path}
          </a>
          {` · ${r.own && r.status === "received" ? "waiting for another admin" : (STATUSES[r.status] ?? r.status)} · ${timeAgo(r.created_at)}`}
        </small>
        {r.own ? (
          <small>This is about your own page, so another admin decides it. You can't see who sent it or what they wrote.</small>
        ) : (
          <small>
            From {r.name}, <a href={`mailto:${encodeURIComponent(r.email).replace("%40", "@")}`}>{r.email}</a>
          </small>
        )}
        {r.details && <pre className="set-box snapshot">{r.details}</pre>}
        {!!r.more && (
          <small>{r.more === 1 ? "1 more report" : `${r.more} more reports`} about this page came later. Only their number is kept.</small>
        )}
        {r.shown && <Shown id={r.id} page={r.shown} personal={r.path.startsWith("/s/")} />}
        {r.counter && (
          <small>
            {r.status === "disabled"
              ? `A counter-notice from ${r.counter.name} was set aside.`
              : `Counter-notice from ${r.counter.name}; it can be restored from ${dayText(r.counter.restore_after)}.`}{" "}
            “{r.counter.details}”{r.counter.passed_on && " It was passed on to the person who reported it."}
          </small>
        )}
      </span>
      {!r.own && (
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
              {r.status === "countered" && (
                <Button small disabled={act.busy} onClick={() => setConfirming("reopen")}>
                  Set counter-notice aside
                </Button>
              )}
              <Button small variant="danger" disabled={act.busy} onClick={() => setConfirming("uphold")}>
                Keep down for good
              </Button>
            </>
          )}
        </span>
      )}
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
      {confirming === "reopen" && (
        <Confirm
          title="Set this counter-notice aside?"
          confirmLabel="Set aside"
          onClose={() => setConfirming(null)}
          onConfirm={() => decide(r.id, "reopen")}
        >
          <p>Do this when it came from the wrong person. {r.path} stays down, and the person who posted it can send a new one.</p>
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
