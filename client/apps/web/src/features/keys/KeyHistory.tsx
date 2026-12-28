/** Every request, those that wait first. The rules are in @cadenza/app-state/keys/receipt. */
import { useEffect, useMemo, useSyncExternalStore } from "react";
import { historyFace, receiptWords, RequestHistory } from "@cadenza/app-state/keys/receipt";
import { strongest } from "@cadenza/key-card";
import { Button, ErrorText, Icon } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import type { HistorySlot } from "./slots.ts";
import "./KeyHistory.css";

export function KeyHistory({ onOpenRequest, onOpenComputer, crypto, pins, store }: HistorySlot) {
  const { client } = useServices();
  const history = useMemo(() => new RequestHistory({ client, tools: { crypto, pins, store }, strongest }), [client, crypto, pins, store]);
  const { rows, shown, known, error } = useSyncExternalStore(history.subscribe, history.getState);
  // A browser gets no push: what came while the page was away shows when the person is back.
  useEffect(() => {
    const seen = () => (document.hidden ? history.leave() : history.back());
    document.addEventListener("visibilitychange", seen);
    if (document.hidden) history.leave();
    const stop = history.start();
    return () => {
      document.removeEventListener("visibilitychange", seen);
      stop();
    };
  }, [history]);
  return (
    <>
      <ErrorText error={error} onRetry={() => void history.load()} />
      {rows?.length === 0 && <p className="set-hint">{receiptWords.none}</p>}
      {!!rows?.length && (
        <ul className="set-cells">
          {rows.slice(0, shown).map((row) => {
            const { title, about, outcome, toComputer } = historyFace(row, known.get(row.id));
            return (
              <li key={row.id} className="key-past">
                <button type="button" className="set-cell set-open" onClick={() => onOpenRequest(row.id)}>
                  <span className="set-tx">
                    <span className="set-ink">{title}</span>
                    {about && <small>{about}</small>}
                    <small className={row.state === "waiting" ? "set-req-warn" : undefined}>{outcome}</small>
                  </span>
                </button>
                <button
                  type="button"
                  className="ibtn"
                  aria-label={toComputer}
                  title={toComputer}
                  onClick={() => onOpenComputer(row.machine)}
                >
                  <Icon name="machine" size={18} />
                </button>
              </li>
            );
          })}
        </ul>
      )}
      {!!rows && rows.length > shown && (
        <Button variant="link" onClick={history.more}>
          {receiptWords.more}
        </Button>
      )}
    </>
  );
}
