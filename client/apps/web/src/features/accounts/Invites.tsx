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
    <section className="panel" aria-labelledby="invites-title">
      <h2 id="invites-title">Invites</h2>
      <InviteForm onSent={load} />
      {error ? <ErrorText error={error} onRetry={load} /> : null}
      {invites && invites.length > 0 && (
        <ul className="list" aria-label="Pending invites">
          {invites.map((i) => (
            <li key={i.id} className="row">
              <div style={{ flex: 1, minWidth: 0 }}>
                <strong>{i.email}</strong>
                <div className="small muted">
                  {i.role === "admin" ? "Admin" : "Member"} · invited by {i.invited_by} {timeAgo(i.created_at)}
                </div>
              </div>
              <button
                className="tool"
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
