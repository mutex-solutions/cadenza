/** Agents' publish and send requests: reading never grants publishing, and what you allow goes out under your name. */
import { useCallback, useEffect, useState } from "react";
import { agentReasonNote, publishAnswerLine, publishRequestLine } from "@cadenza/app-state";
import type { PublishRequest } from "@cadenza/app-transport/api";
import { Button, ErrorText, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";

export function PublishRequests() {
  const { client, toaster } = useServices();
  const [requests, setRequests] = useState<PublishRequest[]>([]);
  const [loadError, setLoadError] = useState<unknown>(null);
  const load = useCallback(() => {
    setLoadError(null);
    client.call("publish-requests").then(
      (r) => setRequests(r.requests),
      (e: unknown) => setLoadError(e),
    );
  }, [client]);
  useEffect(load, [load]);
  const decide = useAction(async (r: PublishRequest, decision: "allow" | "deny") => {
    await client.call("publish-request-decide", { params: { id: r.id }, body: { decision } });
    toaster.show(publishAnswerLine(r, decision), decision === "deny" ? () => void reopen.run(r) : undefined);
    load();
  });
  const reopen = useAction(async (r: PublishRequest) => {
    await client.call("publish-request-undo", { params: { id: r.id } });
    load();
  });
  if (requests.length === 0 && !loadError) return null;
  return (
    <section className="set-section" aria-labelledby="sh-publish">
      <h2 id="sh-publish" className="set-lbl">
        Publish requests
      </h2>
      {loadError ? <ErrorText error={loadError} onRetry={load} /> : null}
      <ul className="set-cells">
        {requests.map((r) => (
          <li key={r.id} className="set-cell set-request">
            <span className="set-tx">
              {publishRequestLine(r)}
              {r.reason && (
                <>
                  <q className="pub-why">{r.reason}</q>
                  <small>{agentReasonNote}</small>
                </>
              )}
            </span>
            <span className="pub-acts">
              <Button small disabled={decide.busy} onClick={() => void decide.run(r, "deny")}>
                Don't allow
              </Button>
              <Button small variant="pri" disabled={decide.busy} onClick={() => void decide.run(r, "allow")}>
                {r.dest === "host" ? "Allow publishing" : "Allow sending"}
              </Button>
            </span>
          </li>
        ))}
      </ul>
      <ErrorText error={decide.error} />
    </section>
  );
}
