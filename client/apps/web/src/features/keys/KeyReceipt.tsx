/** A request that waits no more: what is in use, with Stop, and what became of it. The rules are in app-state's receipt.ts. */
import type { CardView, RequestCard } from "@cadenza/app-state/keys/card";
import type { KnownRow } from "@cadenza/app-state/keys/known";
import type { SignedRequest } from "@cadenza/app-state/keys/parts";
import { faceOf, type KeyFace, type KeyLog } from "@cadenza/app-state/keys/receipt";
import { agentKeys, keptText } from "@cadenza/strings/agentKeys";
import { Button, ErrorText, Icon } from "@cadenza/ui-web";
import { KeyCommand } from "./KeyCommand.tsx";
import { AgentSays, KeyHead } from "./KeyHead.tsx";
import { useNow } from "./useNow.ts";

const words = agentKeys.receipt;

export function KeyReceipt({ known, request, view, card }: { known: KnownRow; request: SignedRequest; view: CardView; card: RequestCard }) {
  const face = faceOf(known, request, useNow());
  const { command } = face;
  return (
    <article className="key-card" aria-label={agentKeys.card.label[request.method === "fill" ? "signIn" : "key"]}>
      <div aria-live="polite">
        <KeyHead
          above={face.above}
          machine={known.row.machine}
          title={face.title}
          computer={known.computer}
          below={face.below}
          by={face.by}
        />
      </div>
      {(face.clock || face.stop) && <InUse clock={face.clock} stop={face.stop} busy={view.busy} onStop={() => void card.stop()} />}
      <ErrorText error={view.error} />
      {face.reason && <p>{face.reason}</p>}
      {command && <KeyCommand label={command} request={request} />}
      {face.log && <UseLog log={face.log} />}
      <AgentSays why={request.why} />
      {face.kept && <p className="key-after">{keptText(face.kept, known.computer)}</p>}
    </article>
  );
}

function InUse({ clock, stop, busy, onStop }: { clock: KeyFace["clock"]; stop: boolean; busy: boolean; onStop: () => void }) {
  const button = stop && (
    <Button busy={busy} onClick={onStop}>
      {words.stop}
    </Button>
  );
  if (!clock) return button;
  return (
    <section className="key-use key-time">
      <div className="key-what">
        <Icon name="clock" size={28} />
        <div>
          <b>{clock.big}</b>
          {clock.small}
        </div>
      </div>
      {clock.share !== undefined && <Meter share={clock.share} />}
      {button}
      <p className="key-after">{words.running}</p>
    </section>
  );
}

/** Time left as a bar. The words beside it say the same. */
export function Meter({ share }: { share: number }) {
  return (
    <span className="key-meter" aria-hidden="true">
      <i style={{ width: `${Math.max(1, share * 100)}%` }} />
    </span>
  );
}

function UseLog({ log }: { log: KeyLog }) {
  return (
    <section className="key-log">
      <h3>{log.usage}</h3>
      {log.items.length > 0 && (
        <ul>
          {log.items.map(({ what, about, bad }, i) => (
            <li key={log.items.length - i}>
              {what === undefined ? <p className="none">{words.omitted}</p> : <p>{what}</p>}
              <small className={bad ? "no" : undefined}>{about}</small>
            </li>
          ))}
          {log.hidden > 0 && (
            <li>
              <p className="none">{words.more(log.hidden)}</p>
            </li>
          )}
        </ul>
      )}
    </section>
  );
}
