/** Share requests at the top of the library: nothing shows until you accept, and requests never notify. */
import { useCallback, useEffect, useState } from "react";
import { newestOnly, receivedItems, shareAnswerLine, shareEvent, shareRequests } from "@cadenza/app-state";
import type { SharedItem } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { ErrorText } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { RequestRow } from "./RequestRow.tsx";
import { keepRequests, lastRequests, type Requests } from "./requestsWait.ts";
import "./sharing.css";

/** `onAnswer` is called with every answer that counts, also when they can't be loaded. */
export function ShareRequests({ onAnswer }: { onAnswer?: () => void }) {
  const { client, onChange, toaster } = useServices();
  const [now, setNow] = useState<Requests | undefined>(() => lastRequests(client));
  const [ask] = useState(newestOnly);
  const failed = useCallback((e: unknown) => setNow((was) => ({ items: was?.items ?? [], error: e })), []);
  /** `quiet`: not asked for by you, so when it fails the requests known before stay as they are. */
  const load = useCallback(
    (quiet = false) => {
      const newest = ask();
      // Public pages too, where the server tells of them: they wait for an answer like copies.
      receivedItems(client).then(
        (items) => newest() && setNow({ items: shareRequests(items), error: null }),
        (e: unknown) => newest() && (quiet ? setNow((was) => was ?? { items: [], error: e }) : failed(e)),
      );
    },
    [client, ask, failed],
  );
  // Only while this shows: an answer that comes after you signed out is not kept.
  useEffect(() => {
    if (!now) return;
    keepRequests(client, now);
    onAnswer?.();
  }, [client, now, onAnswer]);
  useEffect(() => {
    load(true);
    return onChange((e) => {
      if (!e || shareEvent(e.kind)) load(true);
    });
  }, [load, onChange]);
  const answered = (item: SharedItem, decision: string) => {
    load();
    toaster.show(shareAnswerLine(item, decision), () => {
      client.call("shared-undo", { params: { id: item.id } }).then(() => load(), failed);
    });
  };
  const { items, error } = now ?? { items: [], error: null };
  if (items.length === 0 && !error) return null;
  return (
    <section className="share-reqs" aria-labelledby="share-reqs-h">
      <div className="share-reqs-h">
        <h2 id="share-reqs-h">{S.sharing.requests}</h2>
        <span>{S.sharing.requestsHint}</span>
      </div>
      <ErrorText error={error} onRetry={() => load()} />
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
