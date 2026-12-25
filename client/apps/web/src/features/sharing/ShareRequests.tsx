/** Share requests at the top of the library: nothing shows until you accept, and requests never notify. */
import { useCallback, useEffect, useState } from "react";
import { newestOnly, shareAnswerLine, shareEvent, shareRequests } from "@cadenza/app-state";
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
  const [ask] = useState(newestOnly);
  const load = useCallback(() => {
    const newest = ask();
    client.call("shared", { query: {} }).then(
      (r) => {
        if (!newest()) return;
        setError(null);
        setItems(shareRequests(r.items));
      },
      (e: unknown) => newest() && setError(e),
    );
  }, [client, ask]);
  useEffect(() => {
    load();
    return onChange((e) => {
      if (!e || shareEvent(e.kind)) load();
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
      <div className="share-reqs-h">
        <h2 id="share-reqs-h">{S.sharing.requests}</h2>
        <span>{S.sharing.requestsHint}</span>
      </div>
      <ErrorText error={error} onRetry={load} />
      {items.length > 0 && (
        <ul className="share-list">
          {items.map((i) => (
            <RequestRow key={i.id} item={i} onAnswered={answered} />
          ))}
        </ul>
      )}
    </section>
  );
}
