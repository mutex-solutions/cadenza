/** One share request: who sent it and what kind of thing, never the title until you choose Show title. */
import { useState } from "react";
import {
  invitationWords,
  looksLikeWarning,
  NameLine,
  personLabel,
  reasonProblem,
  sharedLine,
  usedBeforeLine,
  wasLine,
} from "@cadenza/app-state";
import type { SharedItem } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { Button, Confirm, ErrorText, Icon, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { SeenAs } from "../names/SeenAs.tsx";
import { ReasonField } from "./ReasonField.tsx";

export function RequestRow({
  item,
  onAnswered,
}: {
  item: SharedItem;
  /** Called with the answered item, as it was before the answer, and the decision. */
  onAnswered: (item: SharedItem, decision: string) => void;
}) {
  const { client } = useServices();
  const [title, setTitle] = useState<string>();
  const show = useAction(async () => setTitle((await client.call("shared-title", { params: { id: item.id } })).title));
  const decide = async (decision: string, reason?: string) => {
    const body = reason ? { decision, reason } : { decision };
    const out = await client.call("shared-decide", { params: { id: item.id }, body });
    onAnswered({ ...out, title: out.title ?? title }, decision);
  };
  const [line] = useState(() => new NameLine(client));
  // An accept makes your @name live, so it goes under the one the card shows.
  const accept = async (decision: string) => {
    const went = await line.go((as) => client.call("shared-decide", { params: { id: item.id }, body: { decision, ...as } }));
    if (went) onAnswered({ ...went.out, title: went.out.title ?? title }, decision);
  };
  const answer = useAction((decision: string) => (decision === "decline" ? decide(decision) : accept(decision)));
  const [blocking, setBlocking] = useState(false);
  const [reason, setReason] = useState("");
  const from = item.from;
  const invited = item.what === "original" ? invitationWords(item) : undefined;
  const was = wasLine(from);
  const warnings = [from.handle ? "" : S.names.noName, looksLikeWarning(from), usedBeforeLine(from)].filter(Boolean);
  return (
    <li className="share-req">
      <div className="share-who">
        <Icon name="people" size={15} />
        {S.sharing.request}
        <span className="mono">
          {from.handle ? S.names.on(from.handle, from.server) : from.server}
          {was && ` · ${was}`}
        </span>
      </div>
      <p className="share-what">
        {invited?.title ?? sharedLine(item, title)}
        {title === undefined && !invited && (
          <Button variant="link" busy={show.busy} onClick={() => void show.run()}>
            {S.sharing.showTitle}
          </Button>
        )}
      </p>
      {invited && <p className="share-may">{invited.may}</p>}
      {warnings.map((w) => (
        <p key={w} className="error" role="note">
          {w}
        </p>
      ))}
      <SeenAs line={line} kind="accept" />
      <div className="share-acts">
        <Button small disabled={answer.busy} onClick={() => void answer.run("decline")}>
          {S.sharing.decline}
        </Button>
        <Button small variant="pri" disabled={answer.busy} onClick={() => void answer.run("once")}>
          {S.sharing.acceptOnce}
        </Button>
        <Button small disabled={answer.busy} onClick={() => void answer.run("always")}>
          {S.sharing.acceptAlways}
        </Button>
        <Button variant="link-danger" className="share-block" disabled={answer.busy} onClick={() => setBlocking(true)}>
          {S.sharing.block}
        </Button>
      </div>
      <ErrorText error={show.error ?? answer.error} />
      {blocking && (
        <Confirm
          title={`Block and report ${from.handle ? `@${from.handle}` : personLabel(from)}?`}
          confirmLabel={S.sharing.block}
          danger
          disabled={!!reasonProblem(reason)}
          onClose={() => setBlocking(false)}
          onConfirm={() => decide("block", reason.trim())}
        >
          <p>
            {invited
              ? S.member.blocking
              : "Everything they sent you is hidden and they can't send you more. The server's admins get a report with what they sent. Undo lifts the block."}
          </p>
          <ReasonField value={reason} onChange={setReason} />
        </Confirm>
      )}
    </li>
  );
}
