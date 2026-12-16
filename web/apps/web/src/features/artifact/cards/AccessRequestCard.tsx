import { agoText, decisionMessage, expiresIn, machineName, sessionName, type Decision, type Names } from "@cadenza/app-state";
import type { AccessRequest } from "@cadenza/app-transport/api";
import { ErrorText, useAction } from "@cadenza/ui-web";
import { useKeys } from "../../../app/keys.tsx";
import { useServices } from "../../../app/services.tsx";
import { inReadingPane } from "../keys.ts";
import type { Notify } from "../notify.ts";

/**
 * An agent asks to read this artifact (R11, R12): who, the agent's own
 * unverified reason, and the five answers. Allow (y) covers agents on that
 * machine; Don't allow (n). Allowing has Undo, which removes the permission.
 */
export function AccessRequestCard({ req, names, keys, notify }: { req: AccessRequest; names: Names; keys: boolean; notify: Notify }) {
  const { client } = useServices();
  const session = names.sessions.find((s) => s.id === req.session_id);
  const who = sessionName(names, req.session_id);
  const machine = machineName(names, req.machine_id);

  const decide = useAction(async (decision: Decision) => {
    await client.call("access-request-decide", { params: { id: req.id }, body: { decision } });
    const undo = decision.startsWith("allow") ? () => removeGrantFor(req) : undefined;
    notify.done(decisionMessage(decision, req, names), undo);
  });

  const removeGrantFor = async (r: AccessRequest) => {
    const access = await client.call("artifact-access", { params: { id: r.artifact_id } });
    const grant = access.grants.find((g) => g.request_id === r.id);
    if (grant) await client.call("grant-remove", { params: { id: grant.id } });
    notify.changed();
  };

  useKeys(
    keys && !decide.busy
      ? {
          allow: (e) => {
            if (!inReadingPane(e.target)) return false;
            void decide.run("allow");
          },
          deny: (e) => {
            if (!inReadingPane(e.target)) return false;
            void decide.run("deny");
          },
        }
      : {},
  );

  return (
    <section className="cz-ask req" aria-label={`${who} wants to read this`}>
      <div className="cz-ask-who">
        <span>Access request</span>
        <span className="cz-mono">
          {agoText(req.created_at)} · {expiresIn(req.expires_at)}
        </span>
      </div>
      <p className="cz-rq">
        <b>{who}</b> on <span className="cz-mono">{machine}</span> wants to read this
        {session?.repo && <small className="cz-mono">{session.repo}</small>}
        <small>It can't see the contents until you allow.</small>
      </p>
      {req.denied_at && (
        <p className="cz-before">
          You said no to {who} on {new Date(req.denied_at).toLocaleDateString()}.
        </p>
      )}
      {req.reason && (
        <blockquote className="cz-why">
          “{req.reason}”<small>The agent's own words, not checked. Make sure they fit what you asked it to do.</small>
        </blockquote>
      )}
      <div className="cz-send two">
        <button type="button" className="cz-btn" onClick={() => void decide.run("deny")} disabled={decide.busy} aria-keyshortcuts="n">
          Don't allow
        </button>
        <button
          type="button"
          className="cz-btn primary"
          onClick={() => void decide.run("allow")}
          disabled={decide.busy}
          aria-keyshortcuts="y"
        >
          Allow on {machine}
        </button>
      </div>
      <div className="cz-more-acts">
        <button type="button" onClick={() => void decide.run("allow-session")} disabled={decide.busy}>
          Only this session
        </button>
        <span aria-hidden="true">·</span>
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
