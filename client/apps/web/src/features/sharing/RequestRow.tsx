/**
 * One share request (R60–R61): who sent it and what kind of thing, never the
 * title until you choose Show title; then Accept this time, Always accept,
 * Decline, or Block and report.
 */
import { useState } from "react";
import { looksLikeWarning, sharedLine } from "@cadenza/app-state";
import type { SharedItem } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { ErrorText, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";

const ANSWERS: [decision: string, label: string][] = [
  ["once", S.sharing.acceptOnce],
  ["always", S.sharing.acceptAlways],
  ["decline", S.sharing.decline],
  ["block", S.sharing.block],
];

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
    <li className="set-cell">
      <span className="set-tx">
        <span>
          {S.sharing.request} · {sharedLine(item, title)}
        </span>
        <small>
          @{item.from.handle} on {item.from.server}
        </small>
        {warning && (
          <small className="error" role="note">
            {warning}
          </small>
        )}
      </span>
      <span className="row">
        {title === undefined && (
          <button type="button" className="cz-btn" disabled={show.busy} onClick={() => void show.run()}>
            {S.sharing.showTitle}
          </button>
        )}
        {ANSWERS.map(([d, label]) => (
          <button
            key={d}
            type="button"
            className={d === "block" ? "cz-btn danger" : "cz-btn"}
            disabled={answer.busy}
            onClick={() => void answer.run(d)}
          >
            {label}
          </button>
        ))}
      </span>
      <ErrorText error={show.error ?? answer.error} />
    </li>
  );
}
