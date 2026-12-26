import {
  decisionMessage,
  editWords,
  machineName,
  muteName,
  requestLine,
  wantsEdit,
  timeAgo,
  type SettingsState,
  type SettingsStore,
} from "@cadenza/app-state";
import type { AccessRequest } from "@cadenza/app-transport/api";
import { ErrorText, useAction } from "@cadenza/ui-web";
import { EditGives, useFollowing } from "../../app/EditGives.tsx";
import { Link } from "../../app/router.tsx";
import { sessionWhere } from "./sessionWhere.ts";
import type { Say } from "./Notice.tsx";

const DECISIONS: Record<string, string> = {
  "allow-session": "Allowed for that session only",
  "allow-edit": "That session can edit it",
  "view-only": "That session can view it, not edit it",
  deny: "Not allowed. The agent is told",
};

/** One request: who asks for what, and the answers. Allow editing waits until it is known which copies update by themselves. */
function RequestRow({
  r,
  state,
  busy,
  decide,
}: {
  r: AccessRequest;
  state: SettingsState;
  busy: boolean;
  decide: (decision: string, said?: string) => void;
}) {
  const session = state.sessions.find((s) => s.id === r.session_id);
  const where = session && sessionWhere(session);
  const edit = wantsEdit(r);
  const following = useFollowing(edit ? r.artifact_id : undefined);
  return (
    <li className="set-cell set-request">
      <span className="set-tx">
        <span className="set-ink">{requestLine(r, state)}</span>
        <small>
          {r.reason ? `Reason (the agent's words): “${r.reason}” · ` : ""}
          {where ? `${where} · ` : ""}
          {timeAgo(r.created_at)} · <Link to={`/a/${encodeURIComponent(r.artifact_id)}`}>Open</Link>
        </small>
        {edit && <EditGives following={following} />}
      </span>
      <span className="set-actions">
        <button className="btn sm" type="button" disabled={busy} onClick={() => decide("deny")}>
          Don't allow
        </button>
        <button className="btn sm" type="button" disabled={busy} onClick={() => decide("allow-session", edit ? "view-only" : undefined)}>
          {edit ? editWords.viewOnly : "Only this session"}
        </button>
        <button
          type="button"
          className="btn pri sm"
          disabled={busy || (edit && !following.ready)}
          onClick={() => decide(edit ? "allow-edit" : "allow")}
        >
          {edit ? editWords.allow : `Allow on ${machineName(state, r.machine_id)}`}
        </button>
      </span>
    </li>
  );
}

/** Access requests waiting for you, and the sessions and machines you muted. */
export function RequestsSection({ store, state, say }: { store: SettingsStore; state: SettingsState; say: Say }) {
  const decide = useAction(async (r: AccessRequest, decision: string, said?: string) => {
    // Read before the answer takes the request off the list.
    const done = decision === "allow" ? decisionMessage(decision, r, state) : DECISIONS[said ?? decision];
    await store.decide(r.id, decision);
    say(done ?? "Answered");
  });
  const unmute = useAction(async (id: string, name: string) => {
    await store.unmute(id);
    say(`${name} can ask again`);
  });
  if (state.requests.length === 0 && state.mutes.length === 0) return null;
  return (
    <section className="set-section" aria-labelledby="set-requests">
      <h2 id="set-requests" className="set-lbl">
        Requests
      </h2>
      <ul className="set-cells">
        {state.requests.map((r) => (
          <RequestRow key={r.id} r={r} state={state} busy={decide.busy} decide={(...how) => void decide.run(r, ...how)} />
        ))}
        {state.mutes.map((m) => {
          const name = muteName(m, state);
          return (
            <li key={m.id} className="set-cell">
              <span className="set-tx">
                <span className="set-ink">{name}</span>
                <small>Muted: can't ask you for anything</small>
              </span>
              <button type="button" className="set-link" disabled={unmute.busy} onClick={() => void unmute.run(m.id, name)}>
                Unmute
              </button>
            </li>
          );
        })}
      </ul>
      <ErrorText error={decide.error ?? unmute.error} />
    </section>
  );
}
