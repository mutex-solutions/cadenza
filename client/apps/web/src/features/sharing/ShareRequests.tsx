/**
 * Share requests at the top of the library (R60–R62): who sent each and
 * what kind of thing, with Accept this time, Always accept, Decline, and
 * Block and report. Nothing shows until you accept, requests never notify,
 * and every answer has Undo. Hidden when nothing waits.
 */
import { useCallback, useEffect, useState } from "react";
import { shareAnswerLine, shareEvent, shareRequests } from "@cadenza/app-state";
import type { SharedItem } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { ErrorText } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { RequestRow } from "./RequestRow.tsx";
import "./sharing.css";

export function ShareRequests() {
  const { client, onChange, toaster } = useServices();
  const [items, setItems] = useState<SharedItem[]>([]);
  const [error, setError] = useState<unknown>(null);
  const load = useCallback(() => {
    client.call("shared", { query: {} }).then(
      (r) => {
        setError(null);
        setItems(shareRequests(r.items));
      },
      (e: unknown) => setError(e),
    );
  }, [client]);
  useEffect(() => {
    load();
    return onChange((e) => {
      if (shareEvent(e.kind)) load();
    });
  }, [load, onChange]);
  const answered = (item: SharedItem, decision: string) => {
    load();
    toaster.show(shareAnswerLine(item, decision), () => {
      client.call("shared-undo", { params: { id: item.id } }).then(load, (e: unknown) => setError(e));
    });
  };
  if (items.length === 0 && !error) return null;
  return (
    <section className="share-reqs" aria-labelledby="share-reqs-h">
      <h2 id="share-reqs-h" className="share-reqs-h">
        {S.sharing.requests}
      </h2>
      <p className="share-reqs-hint">{S.sharing.requestsHint}</p>
      <ErrorText error={error} onRetry={load} />
      {items.length > 0 && (
        <ul className="set-cells">
          {items.map((i) => (
            <RequestRow key={i.id} item={i} onAnswered={answered} />
          ))}
        </ul>
      )}
    </section>
  );
}
