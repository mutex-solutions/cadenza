/** One request that waits: what it is for, the field, Send and Refuse. The rules are in @cadenza/app-state/keys/card. */
import { useEffect, useRef, useState } from "react";
import { cardWords, firstCardView, RequestCard, stopLine, usableKey } from "@cadenza/app-state/keys/card";
import { strongest } from "@cadenza/key-card";
import { S } from "@cadenza/strings";
import { agentKeys } from "@cadenza/strings/agentKeys";
import { Button, ErrorText, Icon, TextField } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import type { RequestSlot } from "./slots.ts";
import "./KeyCard.css";

export function KeyCard({ row, reload, onOpenComputer, crypto, pins, store }: RequestSlot) {
  const { client } = useServices();
  const [view, setView] = useState(firstCardView);
  const card = useRef<RequestCard<typeof store>>(undefined);
  const latest = useRef({ row, reload });
  useEffect(() => {
    latest.current = { row, reload };
  });
  // One card for one request: another id, or another server, starts with an empty field.
  useEffect(() => {
    const mine = new RequestCard({
      client,
      row: latest.current.row,
      tools: { crypto, pins, store },
      strongest,
      reload: () => latest.current.reload(),
      tell: setView,
    });
    card.current = mine;
    void mine.open();
    const seen = () => (document.hidden ? mine.leave() : mine.back());
    const left = () => mine.leave();
    document.addEventListener("visibilitychange", seen);
    // A page the browser keeps for Back keeps its fields too.
    window.addEventListener("pagehide", left);
    return () => {
      document.removeEventListener("visibilitychange", seen);
      window.removeEventListener("pagehide", left);
      mine.close();
    };
  }, [client, row.id, crypto, pins, store]);

  const { step, face, typed, stop, error } = view;
  const sending = step === "sending";
  const warning = face && face.warn !== "no" ? agentKeys[face.warn === "yes" ? "admin" : "unknown"] : undefined;
  return (
    <article className="key-card" aria-label={agentKeys.key} aria-busy={step === "checking" || undefined}>
      {face && (
        <>
          <h2>
            <Icon name="machine" size={20} />
            <span>{cardWords.asks(face.name)}</span>
          </h2>
          <p className="key-addr">{face.address}</p>
          <p>{agentKeys.use(face.name, face.address, face.until)}</p>
          {warning && (
            <p className="key-warn" role="alert">
              <b>{warning.title(face.name)}</b> {warning.text}
            </p>
          )}
        </>
      )}
      {step === "open" && face && (
        <>
          <p className="key-web">{agentKeys.webOnly}</p>
          <TextField
            type="password"
            label={face.label || agentKeys.key}
            value={typed}
            onChange={(e) => card.current?.type(e.target.value)}
            error={typed && !usableKey(typed) ? cardWords.badKey : undefined}
            autoComplete="off"
            autoCapitalize="off"
            autoCorrect="off"
            spellCheck={false}
            mono
          />
        </>
      )}
      {stop && stop !== "failed" && <p role="status">{stopLine(stop, view.name)}</p>}
      <ErrorText error={error} />
      <div className="key-buttons">
        {stop !== "over" && (
          <Button onClick={() => void card.current?.refuse()} disabled={sending}>
            {agentKeys.refuse}
          </Button>
        )}
        {stop === "failed" && <Button onClick={() => void card.current?.open()}>{S.names.again}</Button>}
        {(step === "open" || sending) && face && (
          <Button variant="pri" busy={sending} disabled={!sending && !usableKey(typed)} onClick={() => void card.current?.send()}>
            {agentKeys.send}
          </Button>
        )}
      </div>
      {face && face.says.length > 0 && (
        <section className="key-says">
          <h3>{agentKeys.agentSays}</h3>
          {face.says.map((words, i) => (
            <p key={i}>
              “<bdi>{words}</bdi>”
            </p>
          ))}
        </section>
      )}
      <Button variant="link" onClick={() => onOpenComputer(row.machine)}>
        {cardWords.toComputer}
      </Button>
    </article>
  );
}
