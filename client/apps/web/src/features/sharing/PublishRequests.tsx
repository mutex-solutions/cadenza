/** Agents' publish and send requests: reading never grants publishing, and what you allow goes out under your name. */
import { useCallback, useEffect, useState } from "react";
import { publishAnswerLine, publishRequestLine } from "@cadenza/app-state";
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
    toaster.show(publishAnswerLine(r, decision));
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
          <li key={r.id} className="set-cell">
            <span className="set-tx">{publishRequestLine(r)}</span>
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
