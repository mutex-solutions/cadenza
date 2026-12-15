import { muteName, requestLine, timeAgo, type SettingsState, type SettingsStore } from "@cadenza/app-state";
import { Link } from "../../app/router.tsx";
import { ErrorText } from "../../components/ErrorText.tsx";
import { useAction } from "../../lib/useAsync.ts";
import type { Say } from "./Notice.tsx";

const DECISIONS: Record<string, string> = {
  allow: "Allowed for agents on that machine",
  "allow-session": "Allowed for that session only",
  deny: "Not allowed. The agent is told",
};

/** Access requests waiting for you (R11–R12), and the sessions and machines you muted. */
export function RequestsSection({ store, state, say }: { store: SettingsStore; state: SettingsState; say: Say }) {
  const decide = useAction(async (id: string, decision: string) => {
    await store.decide(id, decision);
    say(DECISIONS[decision] ?? "Answered");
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
          <li key={r.id} className="set-cell set-request">
            <span className="set-tx">
              <span className="set-ink">{requestLine(r, state)}</span>
              <small>
                {r.reason ? `Reason (the agent's words): “${r.reason}” · ` : ""}
                {timeAgo(r.created_at)} · <Link to={`/a/${encodeURIComponent(r.artifact_id)}`}>Open</Link>
              </small>
            </span>
            <span className="set-actions">
              <button type="button" disabled={decide.busy} onClick={() => void decide.run(r.id, "deny")}>
                Don't allow
              </button>
              <button type="button" disabled={decide.busy} onClick={() => void decide.run(r.id, "allow-session")}>
                This session only
              </button>
              <button type="button" className="primary" disabled={decide.busy} onClick={() => void decide.run(r.id, "allow")}>
                Allow
              </button>
            </span>
          </li>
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
