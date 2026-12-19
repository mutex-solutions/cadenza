import { useCallback, useEffect, useState } from "react";
import { timeAgo } from "@cadenza/app-state";
import type { Invite } from "@cadenza/app-transport/api";
import { ErrorText, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { InviteForm } from "./InviteForm.tsx";

/** Settings → People → Invite, for admins in Public mode: new and pending invites. */
export function Invites() {
  const { client } = useServices();
  const [invites, setInvites] = useState<Invite[] | null>(null);
  const [error, setError] = useState<unknown>(null);
  const load = useCallback(() => {
    setError(null);
    client.call("invites").then(
      (r) => setInvites(r.invites),
      (e: unknown) => {
        setInvites(null);
        setError(e);
      },
    );
  }, [client]);
  useEffect(load, [load]);
  const cancel = useAction(async (id: string) => {
    await client.call("invite-revoke", { params: { id } });
    load();
  });
  return (
    <section className="set-section" aria-labelledby="invites-title">
      <h2 id="invites-title" className="set-lbl">
        Invites
      </h2>
      <InviteForm onSent={load} />
      {error ? <ErrorText error={error} onRetry={load} /> : null}
      {invites && invites.length > 0 && (
        <ul className="set-cells set-after-note" aria-label="Pending invites">
          {invites.map((i) => (
            <li key={i.id} className="set-cell">
              <span className="set-tx">
                <span className="set-ink">{i.email}</span>
                <small>
                  {i.role === "admin" ? "Admin" : "Member"} · invited by {i.invited_by} {timeAgo(i.created_at)}
                </small>
              </span>
              <button
                type="button"
                className="set-link bad"
                disabled={cancel.busy}
                onClick={() => void cancel.run(i.id)}
                aria-label={`Cancel invite to ${i.email}`}
              >
                Cancel
              </button>
            </li>
          ))}
        </ul>
      )}
      <ErrorText error={cancel.error} />
    </section>
  );
}
