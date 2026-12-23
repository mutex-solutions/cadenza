/** An agent asks to publish this artifact or send it to a person; Allow goes out under your name. Only Don't allow has Undo: an allowed copy is out already. a allows, n doesn't. */
import { useCallback, useEffect, useState } from "react";
import { agentLabel, agentReasonNote, publishAnswerLine } from "@cadenza/app-state";
import type { PublishRequest } from "@cadenza/app-transport/api";
import { Button, ErrorText, Icon, useAction } from "@cadenza/ui-web";
import { useServices } from "../../../app/services.tsx";
import type { Notify } from "../notify.ts";

export function PublishRequestCards({ artifactId, notify }: { artifactId: string; notify: Notify }) {
  const { client, onChange } = useServices();
  const [requests, setRequests] = useState<PublishRequest[]>([]);
  const load = useCallback(() => {
    client.call("publish-requests").then(
      (r) => setRequests(r.requests.filter((x) => x.artifact_id === artifactId)),
      () => setRequests([]),
    );
  }, [client, artifactId]);
  useEffect(() => {
    load();
    return onChange((e) => {
      if (e.kind.startsWith("publish.")) load();
    });
  }, [load, onChange]);
  const decide = useAction(async (r: PublishRequest, decision: "allow" | "deny") => {
    await client.call("publish-request-decide", { params: { id: r.id }, body: { decision } });
    notify.done(publishAnswerLine(r, decision), decision === "deny" ? () => reopen(r) : undefined);
    load();
  });
  const reopen = async (r: PublishRequest) => {
    await client.call("publish-request-undo", { params: { id: r.id } });
    load();
  };
  return (
    <>
      {requests.map((r) => {
        const who = agentLabel(r.agent);
        const send = r.dest !== "host";
        return (
          <section key={r.id} className="cz-ask" aria-label={send ? `${who} wants to send it` : `${who} wants to publish`}>
            <div className="cz-ask-who">
              <Icon name={send ? "people" : "globe"} size={14} />
              {send ? `${who} wants to send it` : `${who} wants to publish`}
            </div>
            <p className="cz-ask-q">
              {send ? (
                <>
                  To <b>{r.to}</b>, as from you. They get a read-only copy.
                </>
              ) : (
                <>
                  A public copy on <b>{r.host}</b>. Anyone with the link can read it.
                </>
              )}
            </p>
            {r.reason && (
              <blockquote className="cz-why">
                “{r.reason}”<small>{agentReasonNote}</small>
              </blockquote>
            )}
            <div className="cz-send two">
              <Button disabled={decide.busy} onClick={() => void decide.run(r, "deny")} aria-keyshortcuts="n">
                Don't allow
                <kbd aria-hidden="true">n</kbd>
              </Button>
              <Button variant="pri" disabled={decide.busy} onClick={() => void decide.run(r, "allow")} aria-keyshortcuts="a">
                {send ? "Allow sending" : "Allow publishing"}
                <kbd aria-hidden="true">a</kbd>
              </Button>
            </div>
          </section>
        );
      })}
      <ErrorText error={decide.error} />
    </>
  );
}
