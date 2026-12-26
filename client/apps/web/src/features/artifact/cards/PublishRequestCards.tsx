/** An agent asks to publish this artifact or send it to a person; Allow sends the version the card names, under your name. Only Don't allow has Undo: an allowed copy is out already. a allows, n doesn't. */
import { NO_TOLD_AFTER_MS, agentLabel, agentReasonNote, publishAnswerLine, publishPages, publishScope } from "@cadenza/app-state";
import type { PublishRequest } from "@cadenza/app-transport/api";
import { Button, ErrorText, Icon, useAction } from "@cadenza/ui-web";
import { SeenAs } from "../../names/SeenAs.tsx";
import { usePublishRequests } from "../../sharing/usePublishRequests.ts";
import type { Notify } from "../notify.ts";

export function PublishRequestCards({ artifactId, notify, above }: { artifactId: string; notify: Notify; above?: number }) {
  const { requests, answer, lineOf, settled, refused } = usePublishRequests(artifactId, above);
  const decide = useAction(async (r: PublishRequest, decision: "allow" | "deny") => {
    const answered = await answer(r, decision);
    if (!answered) return;
    const { undo } = answered;
    notify.done(publishAnswerLine(r, decision), undo, undo && NO_TOLD_AFTER_MS);
  });
  return (
    <>
      {requests.map((r) => {
        const who = agentLabel(r.agent);
        const send = r.dest !== "host";
        return (
          <section key={r.id} className="cz-ask" aria-label={send ? `${who} wants to send it` : `${who} wants to publish`}>
            <div className="cz-ask-who">
              <Icon name={send ? "people" : "globe"} size={14} />
              <span>{send ? `${who} wants to send it` : `${who} wants to publish`}</span>
            </div>
            <p className="cz-ask-q">
              {send ? (
                <>
                  To <b>{r.to}</b>, as from you. They get a read-only copy.
                </>
              ) : (
                <>
                  A public page on <b>{r.host}</b>. Anybody with the address can read it.
                </>
              )}
            </p>
            <p className="cz-hint">{publishScope(r)}</p>
            {publishPages(r) && <p className="cz-hint">{publishPages(r)}</p>}
            {r.reason && (
              <blockquote className="cz-why">
                “{r.reason}”<small>{agentReasonNote}</small>
              </blockquote>
            )}
            {send && <SeenAs line={lineOf(r.id)} kind="agent" host={r.host_id} />}
            {refused === r.id && <ErrorText error={decide.error} />}
            <div className="cz-send two">
              <Button disabled={decide.busy} onClick={() => void decide.run(r, "deny")} aria-keyshortcuts="n">
                Don't allow
                <kbd aria-hidden="true">n</kbd>
              </Button>
              <Button variant="pri" disabled={decide.busy || !settled} onClick={() => void decide.run(r, "allow")} aria-keyshortcuts="a">
                {send ? "Allow sending" : "Allow publishing"}
                <kbd aria-hidden="true">a</kbd>
              </Button>
            </div>
          </section>
        );
      })}
      {!refused && <ErrorText error={decide.error} />}
    </>
  );
}
