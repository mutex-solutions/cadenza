/** One request by its id: its card while it waits, its receipt from then on. */
import { useEffect, useState } from "react";
import { firstCardView, RequestCard } from "@cadenza/app-state/keys/card";
import type { KeyParts } from "@cadenza/app-state/keys/parts";
import { agentKeys } from "@cadenza/strings/agentKeys";
import { Button, ErrorText } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { CompareFor } from "./KeyComputer.tsx";
import { KeyCard } from "./KeyCard.tsx";
import { KeyReceipt } from "./KeyReceipt.tsx";
import { KeyVeiled } from "./KeyVeiled.tsx";
import { PlainHead } from "./KeyHead.tsx";

export function KeyRequest({ id, tools }: { id: string; tools: KeyParts }) {
  const { client } = useServices();
  const [view, setView] = useState(firstCardView);
  const [card, setCard] = useState<RequestCard>();
  const [comparing, setComparing] = useState(false);
  // One card for one request: another id, or another server, starts with empty fields.
  useEffect(() => {
    const mine = new RequestCard({ client, id, tools, tell: setView });
    setCard(mine);
    void mine.open();
    const seen = () => (document.hidden ? mine.leave() : mine.back());
    // A page the browser keeps for Back would keep its fields too.
    const left = () => mine.forget();
    const shown = (e: PageTransitionEvent) => e.persisted && mine.back();
    document.addEventListener("visibilitychange", seen);
    window.addEventListener("pagehide", left);
    // A browser that stops a page in the background stops the clock of its minute too.
    document.addEventListener("freeze", left);
    window.addEventListener("pageshow", shown);
    return () => {
      document.removeEventListener("visibilitychange", seen);
      window.removeEventListener("pagehide", left);
      document.removeEventListener("freeze", left);
      window.removeEventListener("pageshow", shown);
      mine.close();
    };
  }, [client, id, tools]);

  const { step, known, error } = view;
  if (!card) return null;
  if (step === "gone") return <p className="set-hint">{agentKeys.gone}</p>;
  if (!known) return <ErrorText error={error} onRetry={() => void card.open()} />;
  const { request, row } = known;
  if (comparing)
    return (
      <CompareFor
        machine={row.machine}
        tools={tools}
        onDone={() => {
          setComparing(false);
          void card.open();
        }}
      />
    );
  if (!request) return <KeyVeiled known={known} view={view} card={card} onCompare={() => setComparing(true)} />;
  if (row.state !== "waiting") return <KeyReceipt known={known} request={request} view={view} card={card} />;
  if (step === "open" || step === "sending") return <KeyCard known={known} request={request} view={view} card={card} />;
  return (
    <article className="key-card" aria-label={agentKeys.card.label.key}>
      <PlainHead above={agentKeys.requestFrom} title={known.computer} />
      <p role="status">{step === "unsure" ? agentKeys.card.unsure : agentKeys.card.late}</p>
      <ErrorText error={error} />
      {step !== "unsure" && (
        <div className="btn-row">
          <Button busy={view.busy} onClick={() => void card.refuse()}>
            {agentKeys.card.refuse}
          </Button>
        </div>
      )}
    </article>
  );
}
