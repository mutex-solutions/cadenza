/** Shared with you: accepted copies, share requests (which never notify) and agents' publish requests. */
import { useCallback, useEffect, useRef, useState } from "react";
import type { SharedItem } from "@cadenza/app-transport/api";
import { Button, ErrorText, useAction } from "@cadenza/ui-web";
import { useRowKeys } from "../../app/rowKeys.ts";
import { useServices } from "../../app/services.tsx";
import { PageHeader } from "../../app/shell/PageHeader.tsx";
import { PublishRequests } from "./PublishRequests.tsx";
import { RequestRow } from "./RequestRow.tsx";
import { SharedRow } from "./SharedRow.tsx";
// Shared with you sits on the Settings layout; its styles load with it (they are not in the first bundle).
import "../settings/settings.css";
import "./sharing.css";

export default function SharedPage() {
  const { client } = useServices();
  const [items, setItems] = useState<SharedItem[] | null>(null);
  const [from, setFrom] = useState("");
  const [last, setLast] = useState<SharedItem | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<unknown>(null);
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
            <SharedRow key={i.id} item={i} onFilter={setFrom} />
          ))}
          {items !== null && !error && accepted.length === 0 && requests.length === 0 && (
            <li className="set-cell">
              <small>Nothing shared with you yet.</small>
            </li>
          )}
        </ul>
      </div>
    </>
  );
}
