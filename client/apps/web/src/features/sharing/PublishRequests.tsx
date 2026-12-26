/** Agents' publish and send requests: reading never grants publishing, and what you allow goes out under your name. */
import { NO_TOLD_AFTER_MS, agentReasonNote, publishAnswerLine, publishPages, publishRequestLine, publishScope } from "@cadenza/app-state";
import { errorLine } from "@cadenza/app-transport";
import type { PublishRequest } from "@cadenza/app-transport/api";
import { Button, ErrorText, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { SeenAs } from "../names/SeenAs.tsx";
import { usePublishRequests } from "./usePublishRequests.ts";

export function PublishRequests() {
  const { toaster } = useServices();
  const { requests, error: loadError, load, answer, lineOf, settled, refused } = usePublishRequests();
  const decide = useAction(async (r: PublishRequest, decision: "allow" | "deny") => {
    const answered = await answer(r, decision);
    if (!answered) return;
    const { undo } = answered;
    // The list may be empty by now, so a failed Undo says so in the message, to be tried again.
    const run = undo && (() => void undo().catch((e: unknown) => toaster.show(errorLine(e), run)));
    toaster.show(publishAnswerLine(r, decision), run, run && NO_TOLD_AFTER_MS);
  });
  if (requests.length === 0 && !loadError) return null;
  return (
    <section className="set-section" aria-labelledby="sh-publish">
      <h2 id="sh-publish" className="set-lbl">
        Publish requests
      </h2>
      {loadError ? <ErrorText error={loadError} onRetry={() => void load()} /> : null}
      <ul className="set-cells">
        {requests.map((r) => (
          <li key={r.id} className="set-cell set-request">
            <span className="set-tx">
              {publishRequestLine(r)}
              <small>{publishScope(r)}</small>
              {publishPages(r) && <small>{publishPages(r)}</small>}
              {r.reason && (
                <>
                  <q className="pub-why">{r.reason}</q>
                  <small>{agentReasonNote}</small>
                </>
              )}
              {r.dest !== "host" && <SeenAs line={lineOf(r.id)} kind="agent" host={r.host_id} />}
              {refused === r.id && <ErrorText error={decide.error} />}
            </span>
            <span className="pub-acts">
              <Button small disabled={decide.busy} onClick={() => void decide.run(r, "deny")}>
                Don't allow
              </Button>
              <Button small variant="pri" disabled={decide.busy || !settled} onClick={() => void decide.run(r, "allow")}>
                {r.dest === "host" ? "Allow publishing" : "Allow sending"}
              </Button>
            </span>
          </li>
        ))}
      </ul>
      {!refused && <ErrorText error={decide.error} />}
    </section>
  );
}
