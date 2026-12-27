/** Share requests at the top of the library: nothing shows until you accept, and requests never notify. */
import { useCallback, useEffect, useState } from "react";
import { canUndoAnswer, newestOnly, receivedItems, shareAnswerLine, shareEvent, shareRequests } from "@cadenza/app-state";
import type { SharedItem } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { ErrorText } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { RequestRow } from "./RequestRow.tsx";
import { keepRequests, lastRequests, showsRequests, type Requests } from "./requestsWait.ts";
import "./sharing.css";

export function ShareRequests({
  known = false,
}: {
  /** They were asked for just now: the answer is kept. No more once something changed before this listened. */ known?: boolean;
}) {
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
  }, [client, now]);
  useEffect(() => {
    if (!known) load(true);
    return onChange((e) => {
      if (!e || shareEvent(e.kind)) load(true);
    });
  }, [load, onChange, known]);
  const answered = (item: SharedItem, decision: string) => {
    load();
    const undo = () => {
      client.call("shared-undo", { params: { id: item.id } }).then(() => load(), failed);
    };
    toaster.show(shareAnswerLine(item, decision), canUndoAnswer(item, decision) ? undo : undefined);
  };
  if (!now || !showsRequests(now)) return null;
  const { items, error } = now;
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
