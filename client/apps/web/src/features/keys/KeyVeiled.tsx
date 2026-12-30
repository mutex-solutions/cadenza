/** A request this device can't check: its computer, when, and how it stands. Nothing of what it was about. */
import type { CardView, RequestCard } from "@cadenza/app-state/keys/card";
import type { KnownRow } from "@cadenza/app-state/keys/known";
import { veiledFace } from "@cadenza/app-state/keys/receipt";
import { agentKeys, keptText } from "@cadenza/strings/agentKeys";
import { Button, ErrorText } from "@cadenza/ui-web";
import { KeyChanged } from "./KeyChanged.tsx";
import { PlainHead } from "./KeyHead.tsx";
import { useNow } from "./useNow.ts";

const words = agentKeys.veiled;

export function KeyVeiled({ known, view, card, onCompare }: { known: KnownRow; view: CardView; card: RequestCard; onCompare: () => void }) {
  const face = veiledFace(known, useNow());
  const { veil } = known;
  return (
    <article className="key-card" aria-label={agentKeys.computers.label}>
      <PlainHead above={face.above} title={face.title} below={face.below} />
      {veil === "changed" ? (
        <KeyChanged computer={known.computer} />
      ) : (
        <p>
          {veil === "removed" ? words.removed(face.title) : words[veil === "update" ? "update" : veil === "broken" ? "broken" : "first"]}
        </p>
      )}
      <ErrorText error={view.error} />
      {!face.removed && (
        <div className="btn-row">
          {face.refuse && (
            <Button busy={view.busy} onClick={() => void card.refuse()}>
              {agentKeys.card.refuse}
            </Button>
          )}
          {face.stop && (
            <Button busy={view.busy} onClick={() => void card.stop()}>
              {agentKeys.receipt.stop}
            </Button>
          )}
          {(veil === "compare" || veil === "changed") && (
            <Button variant={veil === "compare" ? "pri" : undefined} onClick={onCompare}>
              {words.compare}
            </Button>
          )}
        </div>
      )}
      {face.kept && <p className="key-after">{keptText(face.kept, known.computer)}</p>}
    </article>
  );
}
