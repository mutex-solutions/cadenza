import { useCallback, useEffect, useState } from "react";
import { dayLabel } from "@cadenza/app-state/web";
import type { Invite, InviteOutput, SigninSettings } from "@cadenza/app-transport/api";
import { Button, ErrorText, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { useLatest } from "../../app/useLatest.ts";
import { Link } from "../../app/router.tsx";
import { EmailSetup } from "./EmailSetup.tsx";
import { InviteReceipt } from "./InviteReceipt.tsx";
import { InviteForm } from "./InviteForm.tsx";

/** Admin → Invites (Public mode): invite someone, and the invites not yet accepted, with Resend and Revoke. */
export function InvitesSection({ owner = false }: { owner?: boolean }) {
  const { client } = useServices();
  const [invites, setInvites] = useState<Invite[] | null>(null);
  const [error, setError] = useState<unknown>(null);
  const [sent, setSent] = useState<{ invite: InviteOutput; resent: boolean } | null>(null);
  const [done, setDone] = useState("");
  const begin = useLatest();
  const load = useCallback(() => {
    const latest = begin();
    setError(null);
    client.call("invites").then(
      (r) => latest() && setInvites(r.invites),
      (e: unknown) => {
        if (!latest()) return;
        setInvites(null);
        setError(e);
      },
    );
  }, [client, begin]);
  useEffect(load, [load]);
  // When they can't be read, the form is there and the server says what is missing.
  const [signin, setSignin] = useState<SigninSettings | null>(null);
  useEffect(() => void client.call("signin-settings").then(setSignin, () => undefined), [client]);
  const noCode = !!signin && (!signin.email_link || (!!signin.sso?.on && !!signin.sso.only));
  const update = useAction(async (i: Invite, resend: boolean) => {
    setDone("");
    try {
      // Revoke first, then make the new one: a failure leaves no live link rather than two, and an
      // invite already accepted or revoked elsewhere stops here (404) instead of minting a fresh one.
      await client.call("invite-revoke", { params: { id: i.id } });
      setSent((last) => (last?.invite.id === i.id ? null : last));
      if (!resend) {
        setDone(`Revoked the invite to ${i.email}`);
        return;
      }
      try {
        setSent({ invite: await client.call("invite-create", { body: { email: i.email, role: i.role } }), resent: true });
      } catch (e) {
        throw new Error(
          `The old invite to ${i.email} is revoked, but a new one couldn't be made: ${e instanceof Error ? e.message : String(e)}`,
          { cause: e },
        );
      }
    } finally {
      load();
    }
  });
  return (
    <>
      <section className="set-section" aria-labelledby="invite-new-title">
        <h2 id="invite-new-title" className="set-lbl">
          Invite someone
        </h2>
        <div className="set-cells">
          <div className="set-form">
            {signin && !signin.mail_ready ? (
              <EmailSetup />
            ) : noCode ? (
              <p>
                Invites need the sign-in method Email code, which is off. Turn it on under{" "}
                <Link to="/admin/signin">Sign-up and sign-in</Link>, then invite people here.
              </p>
            ) : (
              <InviteForm
                owner={owner}
                onSent={(invite) => {
                  setSent({ invite, resent: false });
                  setDone("");
                  load();
                }}
              />
            )}
          </div>
        </div>
      </section>
      <section className="set-section" aria-labelledby="invites-title">
        <h2 id="invites-title" className="set-lbl">
          Pending
        </h2>
        {sent && <InviteReceipt key={sent.invite.id} {...sent} />}
        {done && (
          <p className="set-hint" role="status">
            {done}
          </p>
        )}
        {error ? <ErrorText error={error} onRetry={load} /> : null}
        {!error && invites === null && <p className="set-hint">Loading…</p>}
        {invites && (
          <ul className="set-cells" aria-label="Pending invites">
            {invites.map((i) => (
              <li key={i.id} className="set-cell set-request">
                <span className="set-tx">
                  <span className="set-ink">{i.email}</span>
                  <small>
                    {i.role === "admin" ? "Admin" : "Member"} · invited by {i.invited_by} {dayLabel(i.created_at)} · expires{" "}
                    {new Date(i.expires_at).toLocaleDateString("en-GB", { day: "numeric", month: "short" })}
                  </small>
                </span>
                {/* An admin's invite is the owner's to resend or cancel (as an admin's account is). */}
                {(owner || i.role !== "admin") && (
                  <span className="set-actions">
                    <Button
                      variant="link"
                      disabled={update.busy}
                      onClick={() => void update.run(i, true)}
                      aria-label={`Resend the invite to ${i.email}`}
                    >
                      Resend
                    </Button>
                    <Button
                      variant="link-danger"
                      disabled={update.busy}
                      onClick={() => void update.run(i, false)}
                      aria-label={`Revoke the invite to ${i.email}`}
                    >
                      Revoke
                    </Button>
                  </span>
                )}
              </li>
            ))}
            {invites.length === 0 && (
              <li className="set-cell">
                <span className="set-tx">
                  <small>No pending invites. Accepted invites show up in Users.</small>
                </span>
              </li>
            )}
          </ul>
        )}
        <ErrorText error={update.error} />
      </section>
    </>
  );
}
