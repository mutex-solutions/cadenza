/**
 * One share request (R60–R61): who sent it and what kind of thing, never the
 * title until you choose Show title; then Accept this time, Always accept,
 * Decline, or Block and report.
 */
import { useState } from "react";
import { looksLikeWarning, sharedLine } from "@cadenza/app-state";
import type { SharedItem } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { Button, ErrorText, Icon, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";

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
  const answer = useAction(async (decision: string) => {
    const out = await client.call("shared-decide", { params: { id: item.id }, body: { decision } });
    onAnswered({ ...out, title: out.title ?? title }, decision);
  });
  const warning = looksLikeWarning(item.from);
  return (
    <li className="share-req">
      <div className="share-who">
        <Icon name="people" size={15} />
        {S.sharing.request}
        <span className="mono">
          @{item.from.handle} on {item.from.server}
        </span>
      </div>
      <p className="share-what">
        {sharedLine(item, title)}
        {title === undefined && (
          <Button variant="link" busy={show.busy} onClick={() => void show.run()}>
            {S.sharing.showTitle}
          </Button>
        )}
      </p>
      {warning && (
        <p className="error" role="note">
          {warning}
        </p>
      )}
      <div className="share-acts">
        <Button small disabled={answer.busy} onClick={() => void answer.run("decline")}>
          {S.sharing.decline}
        </Button>
        <Button small disabled={answer.busy} onClick={() => void answer.run("once")}>
          {S.sharing.acceptOnce}
        </Button>
        <Button small variant="pri" disabled={answer.busy} onClick={() => void answer.run("always")}>
          {S.sharing.acceptAlways}
        </Button>
        <Button variant="link-danger" className="share-block" disabled={answer.busy} onClick={() => void answer.run("block")}>
          {S.sharing.block}
        </Button>
      </div>
      <ErrorText error={show.error ?? answer.error} />
    </li>
  );
}
