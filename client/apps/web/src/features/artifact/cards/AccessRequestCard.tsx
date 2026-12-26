import {
  agoText,
  decisionMessage,
  expiresIn,
  machineName,
  sessionName,
  editWords,
  wantsEdit,
  type Decision,
  type Names,
} from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import type { AccessRequest } from "@cadenza/app-transport/api";
import { ErrorText, useAction } from "@cadenza/ui-web";
import { EditGives, useFollowing } from "../../../app/EditGives.tsx";
import { useServices } from "../../../app/services.tsx";
import { AlsoLinks } from "../../sharing/AlsoLinks.tsx";
import type { Notify } from "../notify.ts";

/**
 * An agent asks to read this artifact, or to add versions to it, giving its own unverified reason; allowing has Undo.
 * a allows what it asks, n doesn't.
 */
export function AccessRequestCard({
  req,
  names,
  notify,
  received,
}: {
  req: AccessRequest;
  names: Names;
  notify: Notify;
  received?: boolean;
}) {
  const { client } = useServices();
  const session = names.sessions.find((s) => s.id === req.session_id);
  const who = sessionName(names, req.session_id);
  const machine = machineName(names, req.machine_id);
  const edit = wantsEdit(req);
  const following = useFollowing(edit ? req.artifact_id : undefined);
  const wants = edit ? "wants to edit this" : "wants to read this";

  const decide = useAction(async (decision: Decision) => {
    await client.call("access-request-decide", { params: { id: req.id }, body: { decision } });
    const undo = decision.startsWith("allow") ? () => reopen(req) : undefined;
    notify.done(decisionMessage(decision, req, names), undo);
  });

  // Undo takes the permission back and the request waits here again.
  const reopen = async (r: AccessRequest) => {
    await client.call("access-request-undo", { params: { id: r.id } });
    notify.changed();
  };

  return (
    <section className="cz-ask req" aria-label={`${who} ${wants}`}>
      <div className="cz-ask-who">
        <span>Access request</span>
        <span className="cz-mono">
          {agoText(req.created_at)} · {expiresIn(req.expires_at)}
        </span>
      </div>
      <p className="cz-rq">
        <b>{who}</b> on <span className="cz-mono">{machine}</span> {wants}
        {session?.repo && <small className="cz-mono">{session.repo}</small>}
        {edit ? <EditGives following={following} /> : <small>{S.artifact.readRequest}</small>}
      </p>
      {req.denied_at && (
        <p className="cz-before">
          You said no to another session on {machine} on {new Date(req.denied_at).toLocaleDateString()}.
        </p>
      )}
      {req.reason && (
        <blockquote className="cz-why">
          “{req.reason}”<small>The agent's own words, not checked. Make sure they fit what you asked it to do.</small>
        </blockquote>
      )}
      {!received && <AlsoLinks about="request" className="cz-hint" />}
      <div className="cz-send two">
        <button type="button" className="cz-btn" onClick={() => void decide.run("deny")} disabled={decide.busy} aria-keyshortcuts="n">
          Don't allow
          <kbd aria-hidden="true">n</kbd>
        </button>
        {edit && (
          <button type="button" className="cz-btn" onClick={() => void decide.run("allow-session")} disabled={decide.busy}>
            {editWords.viewOnly}
          </button>
        )}
        <button
          type="button"
          className="cz-btn primary"
          onClick={() => void decide.run(edit ? "allow-edit" : "allow")}
          disabled={decide.busy || (edit && !following.ready)}
          aria-keyshortcuts="a"
        >
          {edit ? editWords.allow : `Allow on ${machine}`}
          <kbd aria-hidden="true">a</kbd>
        </button>
      </div>
      <div className="cz-more-acts">
        {!edit && (
          <>
            <button type="button" onClick={() => void decide.run("allow-session")} disabled={decide.busy}>
              Only this session
            </button>
            <span aria-hidden="true">·</span>
          </>
        )}
        <button type="button" onClick={() => void decide.run("deny-mute-session")} disabled={decide.busy}>
          Don't allow and mute this session
        </button>
        <span aria-hidden="true">·</span>
        <button type="button" onClick={() => void decide.run("deny-mute-machine")} disabled={decide.busy}>
          Mute {machine}
        </button>
      </div>
      <ErrorText error={decide.error} />
    </section>
  );
}
