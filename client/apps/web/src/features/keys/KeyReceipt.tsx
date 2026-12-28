/** One request after it was answered, or closed without an answer, and Stop. The rules are in @cadenza/app-state/keys/receipt. */
import { useEffect, useMemo, useRef, useSyncExternalStore } from "react";
import { canStop, Receipt, receiptFace, receiptWords } from "@cadenza/app-state/keys/receipt";
import { strongest } from "@cadenza/key-card";
import { agentKeys } from "@cadenza/strings/agentKeys";
import { Button, ErrorText } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import type { RequestSlot } from "./slots.ts";
import "./KeyCard.css";
import "./KeyReceipt.css";

export function KeyReceipt({ row, reload, onOpenComputer, crypto, pins, store }: RequestSlot) {
  const { client } = useServices();
  const receipt = useMemo(() => new Receipt({ client, tools: { crypto, pins, store }, strongest }), [client, crypto, pins, store]);
  const { known, busy, error, unchecked } = useSyncExternalStore(receipt.subscribe, receipt.getState);
  const latest = useRef(reload);
  useEffect(() => {
    latest.current = reload;
  });
  useEffect(() => receipt.show(row, () => latest.current()), [receipt, row]);
  const { title, address, lines, warning, next } = receiptFace(row, known, strongest, agentKeys);
  return (
    <section className="key-card" aria-label={title}>
      <h2 aria-live="polite">{title}</h2>
      {address && <p className="key-addr">{address}</p>}
      {lines.length > 0 && (
        <dl className="key-lines">
          {lines.map(({ name, value }) => (
            <div key={name}>
              <dt>{name}</dt>
              <dd>{value}</dd>
            </div>
          ))}
        </dl>
      )}
      {warning && (
        <p className="key-warn" role="alert">
          {warning}
        </p>
      )}
      {next && <p>{next}</p>}
      <ErrorText error={error ?? unchecked} />
      {canStop(row) && (
        <div className="key-buttons">
          <Button busy={busy} onClick={() => void receipt.stop()}>
            {agentKeys.stop}
          </Button>
        </div>
      )}
      <Button variant="link" onClick={() => onOpenComputer(row.machine)}>
        {receiptWords.toComputer}
      </Button>
    </section>
  );
}
