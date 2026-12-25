/** Shared with you: accepted copies, share requests (which never notify) and agents' publish requests. */
import { useCallback, useEffect, useRef, useState } from "react";
import { type CopyToReport, versionIn } from "@cadenza/app-state";
import type { SharedItem } from "@cadenza/app-transport/api";
import { Button, ErrorText, useAction } from "@cadenza/ui-web";
import { navigate, useSearch } from "../../app/router.tsx";
import { useRowKeys } from "../../app/rowKeys.ts";
import { useServices } from "../../app/services.tsx";
import { PageHeader } from "../../app/shell/PageHeader.tsx";
import { SHARED_PATH } from "./path.ts";
import { PublishRequests } from "./PublishRequests.tsx";
import { ReportDialog } from "./ReportDialog.tsx";
import { RequestRow } from "./RequestRow.tsx";
import { SharedRow } from "./SharedRow.tsx";
// Shared with you sits on the Settings layout; its styles load with it (they are not in the first bundle).
import "../settings/settings.css";
import "./sharing.css";

/** The copy a link asks to report (?report=, see reportPath). The question opens once and leaves the address. */
function useReporting() {
  const search = useSearch();
  const [reporting, setReporting] = useState<CopyToReport | null>(null);
  useEffect(() => {
    const q = new URLSearchParams(search);
    const id = q.get("report");
    if (!id) return;
    setReporting({ id, version: versionIn(q) });
    navigate(SHARED_PATH, { replace: true });
  }, [search]);
  return [reporting, setReporting] as const;
}

export default function SharedPage() {
  const { client } = useServices();
  const [items, setItems] = useState<SharedItem[] | null>(null);
  const [from, setFrom] = useState("");
  const [last, setLast] = useState<SharedItem | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<unknown>(null);
  const [reporting, setReporting] = useReporting();
  const seq = useRef(0);
  const load = useCallback(() => {
    const n = ++seq.current;
    setLoading(true);
    setError(null);
    client.call("shared", { query: from ? { from } : {} }).then(
      (r) => {
        if (n !== seq.current) return;
        setItems(r.items);
        setLoading(false);
      },
      (e: unknown) => {
        if (n !== seq.current) return;
        setLoading(false);
        setError(e);
      },
    );
  }, [client, from]);
  useEffect(load, [load]);
  const undo = useAction(async (id: string) => {
    await client.call("shared-undo", { params: { id } });
    setLast(null);
    load();
  });
  const answered = (item: SharedItem) => {
    setLast(item);
    load();
  };
  const list = useRef<HTMLUListElement>(null);
  useRowKeys(list, "a[href]", { main: true });
  const requests = (items ?? []).filter((i) => i.state === "request");
  const accepted = (items ?? []).filter((i) => i.state === "accepted");
  const reported = reporting ? items?.find((i) => i.id === reporting.id) : undefined;
  return (
    <>
      <PageHeader crumbs={[{ label: "Shared with you" }]} />
      <div className="set">
        <h1 tabIndex={-1}>Shared with you</h1>
        <ErrorText error={error} onRetry={load} />
        {loading && items === null && !error ? <p className="small muted">Loading…</p> : null}
        <ErrorText error={undo.error} />
        {last && (
          <p className="set-box" role="status">
            Answered.{" "}
            <Button variant="link" busy={undo.busy} onClick={() => void undo.run(last.id)}>
              Undo
            </Button>
          </p>
        )}
        {reporting && items && !reported && (
          <p className="set-box" role="status">
            This copy is no longer shared with you, so it can't be reported.
          </p>
        )}
        {from && (
          <Button small onClick={() => setFrom("")}>
            Everyone
          </Button>
        )}
        <PublishRequests />
        {requests.length > 0 && (
          <section className="set-section" aria-labelledby="sh-requests">
            <h2 id="sh-requests" className="set-lbl">
              Share requests
            </h2>
            <p className="set-hint">Share requests from people you haven't accepted never notify.</p>
            <ul className="set-cells">
              {requests.map((i) => (
                <RequestRow key={i.id} item={i} onAnswered={answered} />
              ))}
            </ul>
          </section>
        )}
        <ul ref={list} className="set-cells" aria-label="Shared with you" data-keylist>
          {accepted.map((i) => (
            <SharedRow key={i.id} item={i} onFilter={setFrom} onReport={setReporting} />
          ))}
          {items !== null && !error && accepted.length === 0 && requests.length === 0 && (
            <li className="set-cell">
              <small>Nothing shared with you yet.</small>
            </li>
          )}
        </ul>
        {reporting && reported && <ReportDialog copy={reporting} title={reported.title ?? ""} onClose={() => setReporting(null)} />}
      </div>
    </>
  );
}
