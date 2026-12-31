/** One request that waits: who asks, for what, how the values get there, and the fields. Only checked words stand here. */
import { choicesFor, type CardView, type RequestCard } from "@cadenza/app-state/keys/card";
import type { KnownRow } from "@cadenza/app-state/keys/known";
import type { Duration, SignedRequest } from "@cadenza/app-state/keys/parts";
import { agentOf, asksText, couldText, howText, isPasskey, staysTexts, titleOf } from "@cadenza/app-state/keys/plan";
import { choiceEnd } from "@cadenza/app-state/keys/times";
import { agentKeys } from "@cadenza/strings/agentKeys";
import { ErrorText, Icon, Segmented } from "@cadenza/ui-web";
import { KeyCommand } from "./KeyCommand.tsx";
import { KeyFields } from "./KeyFields.tsx";
import { AgentSays, broken, KeyHead } from "./KeyHead.tsx";
import { useLargeText } from "./useLargeText.ts";
import { useNow } from "./useNow.ts";

const words = agentKeys.card;

export function KeyCard({ known, request, view, card }: { known: KnownRow; request: SignedRequest; view: CardView; card: RequestCard }) {
  const { computer, row } = known;
  const fill = request.method === "fill";
  const large = useLargeText();
  const now = useNow();
  const end = choiceEnd(request.asked, view, now);
  return (
    <article
      className="key-card"
      aria-labelledby="key-asks"
      data-tight={(fill && large) || undefined}
      data-large={(!fill && large) || undefined}
    >
      <div id="key-asks">
        <KeyHead
          above={{ before: `${agentOf(request)} on `, computer, after: ` ${asksText(request)}` }}
          machine={row.machine}
          title={titleOf(request)}
          computer={computer}
          below={request.submit ? words.submits : undefined}
        />
      </div>
      <AgentSays why={request.why} />
      {isPasskey(request) ? <PasskeyLine computer={computer} /> : <Reads request={request} pick={view.pick} />}
      {request.duration ? (
        <KeyTime end={end} request={request} pick={view.pick} onPick={(d) => card.pick(d)} />
      ) : (
        !fill && <KeyCommand label={words.once} request={request} />
      )}
      <ErrorText error={view.error} />
      <KeyFields end={end} request={request} view={view} card={card} />
    </article>
  );
}

function PasskeyLine({ computer }: { computer: string }) {
  return (
    <div className="key-reads">
      <p>
        <Icon name="key" size={18} />
        <span>
          <b>{words.passkey.what}</b> {words.passkey.how(computer)}
        </span>
      </p>
    </div>
  );
}

/** How the values get there and who could read them. With large text the style puts it below the fields. */
function Reads({ request, pick }: { request: SignedRequest; pick: Duration }) {
  const how = howText(request, pick);
  return (
    <div className="key-reads">
      <p>
        <Icon name="key" size={18} />
        <span>
          {how.text}
          {how.code && <b>{broken(how.code)}</b>}
          {how.end}
        </span>
      </p>
      {request.method !== "fill" && (
        <p>
          <Icon name="eye" size={18} />
          <span>{couldText(request)}</span>
        </p>
      )}
      {staysTexts(request).map((text) => (
        <p key={text}>
          <Icon name="info" size={18} />
          <span>{text}</span>
        </p>
      ))}
    </div>
  );
}

/** The planned use, the choice, and what follows it. The choice stays where it is when Once takes the rest away. */
function KeyTime({
  request,
  pick,
  onPick,
  end,
}: {
  end: string;
  request: SignedRequest;
  pick: Duration;
  onPick: (duration: Duration) => void;
}) {
  const fill = request.method === "fill";
  const options = choicesFor(request).map((d) => ({
    value: String(d),
    label: words.times[d],
    note: d === request.duration ? words.asked : undefined,
  }));
  return (
    <section className={`key-use key-time${pick ? "" : " single"}`}>
      {!fill && <KeyCommand label={pick ? words.planned : words.thisCommand} request={request} />}
      <Segmented label={words.howLong} options={options} value={String(pick)} onChange={(d) => onPick(Number(d) as Duration)} />
      {pick > 0 && (
        <div className="key-what">
          <Icon name="clock" size={28} />
          <div>
            <b>{fill ? words.pageAgain : words.andAny}</b>
            {words.until(end)}
            <p>{words.important}</p>
          </div>
        </div>
      )}
    </section>
  );
}
