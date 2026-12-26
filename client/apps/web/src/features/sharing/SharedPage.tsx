/** Shared with you: accepted copies and public pages, share requests (which never notify) and agents' publish requests. */
import { useCallback, useEffect, useRef, useState } from "react";
import { canUndoAnswer, heardHas, receivedItems, shareAnswerLine, shareEvent, versionIn, type CopyToReport } from "@cadenza/app-state";
import type { SharedItem } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { Button, ErrorText, useAction } from "@cadenza/ui-web";
import { navigate, useSearch } from "../../app/router.tsx";
import { useRowKeys } from "../../app/rowKeys.ts";
import { useServices } from "../../app/services.tsx";
import { PageHeader } from "../../app/shell/PageHeader.tsx";
import { SHARED_PATH } from "./path.ts";
import { PublishRequests } from "./PublishRequests.tsx";
import { RemoveDialog } from "./RemoveDialog.tsx";
import { ReportDialog } from "./ReportDialog.tsx";
import { RequestRow } from "./RequestRow.tsx";
import { SharedRow } from "./SharedRow.tsx";
import { useRemoveReceived } from "./useRemoveReceived.ts";
// Shared with you sits on the Settings layout; its styles load with it (they are not in the first bundle).
import "../settings/settings.css";
import "./sharing.css";

/**
 * What a copy's own page asks for: to report it (?report=, see reportPath) or remove it (?remove=). The question opens
 * once and leaves the address.
 */
function useAsked() {
  const search = useSearch();
  const [reporting, setReporting] = useState<CopyToReport | null>(null);
  const [removing, setRemoving] = useState("");
  useEffect(() => {
    const q = new URLSearchParams(search);
    const id = q.get("report");
    const remove = q.get("remove");
    if (!id && !remove) return;
    if (id) setReporting({ id, version: versionIn(q) });
    else setRemoving(remove ?? "");
    navigate(SHARED_PATH, { replace: true });
  }, [search]);
  return { reporting, setReporting, removing, setRemoving };
}

export default function SharedPage() {
  const { client, onChange, toaster } = useServices();
  const [items, setItems] = useState<SharedItem[] | null>(null);
  const [from, setFrom] = useState("");
  const [last, setLast] = useState<{ id: string; message: string } | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<unknown>(null);
  const { reporting, setReporting, removing, setRemoving } = useAsked();
  const seq = useRef(0);
  const load = useCallback(() => {
    const n = ++seq.current;
    setLoading(true);
    setError(null);
    receivedItems(client, from).then(
      (now) => {
        if (n !== seq.current) return;
        setItems(now);
        setLoading(false);
      },
      (e: unknown) => {
        if (n !== seq.current) return;
        setLoading(false);
        setError(e);
      },
    );
  }, [client, from]);
  // An Undo pressed later loads what is chosen by then.
  const latest = useRef(load);
  useEffect(() => {
    latest.current = load;
    load();
    return onChange((e) => {
      if (!e || shareEvent(e.kind)) load();
    });
  }, [load, onChange]);
  const remove = useRemoveReceived(true, (id) => {
    setLast((it) => (it?.id === id ? null : it));
    latest.current();
  });
  const undo = useAction(async (id: string) => {
    await client.call("shared-undo", { params: { id } });
    setLast(null);
    load();
  });
  const answered = (item: SharedItem, decision: string) => {
    const message = shareAnswerLine(item, decision);
    if (canUndoAnswer(item, decision)) setLast({ id: item.id, message });
    else {
      setLast(null);
      toaster.show(message);
    }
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
            {last.message}{" "}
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
        {requests.length > 0 && (
          <section className="set-section" aria-labelledby="sh-requests">
            <h2 id="sh-requests" className="set-lbl">
              Share requests
            </h2>
            <p className="set-hint">{S.sharing.requestsHint}</p>
            <ul className="share-list">
              {requests.map((i) => (
                <RequestRow key={i.id} item={i} onAnswered={answered} />
              ))}
            </ul>
          </section>
        )}
        <ul ref={list} className="set-cells share-copies" aria-label="Shared with you" data-keylist>
          {accepted.map((i) => (
            <SharedRow
              key={i.id}
              item={i}
              mixed={heardHas(client, "share")}
              onFilter={setFrom}
              onReport={setReporting}
              onRemove={remove && ((it) => void remove(it))}
            />
          ))}
          {items !== null && !error && accepted.length === 0 && requests.length === 0 && (
            <li className="set-cell">
              <small>Nothing shared with you yet.</small>
            </li>
          )}
        </ul>
        <PublishRequests />
        {removing && items && remove && (
          <RemoveDialog id={removing} listed={accepted.find((i) => i.id === removing)} onRemove={remove} onClose={() => setRemoving("")} />
        )}
        {reporting && reported && <ReportDialog copy={reporting} title={reported.title ?? ""} onClose={() => setReporting(null)} />}
      </div>
    </>
  );
}
