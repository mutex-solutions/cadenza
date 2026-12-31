import { errorLine, PlainError } from "@cadenza/app-transport";
import { askServerHas } from "@cadenza/app-state";
import { useCallback, useEffect, useState } from "react";
import { dayLabel } from "@cadenza/app-state/web";
import { MemberLinks } from "./MemberLinks.tsx";
import type { InviteLink, Invite, InviteOutput, SigninSettings } from "@cadenza/app-transport/api";
import { Button, ErrorText, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { useLatest } from "../../app/useLatest.ts";
import { Link } from "../../app/router.tsx";
import { EmailSetup } from "./EmailSetup.tsx";
import { InviteReceipt, inviteExpiry } from "./InviteReceipt.tsx";
import { InviteForm } from "./InviteForm.tsx";

/** Admin → Invites (Public mode): invite someone, and the invites not yet accepted, with Resend and Revoke. */
export function InvitesSection({ owner = false }: { owner?: boolean }) {
  const { client } = useServices();
  // Undefined until the first reply; null if the server only supports email.
  const [links, setLinks] = useState<InviteLink[] | null>();
  const [invites, setInvites] = useState<Invite[] | null>(null);
  const [error, setError] = useState<unknown>(null);
  const [sent, setSent] = useState<{ invite: InviteOutput; resent: boolean } | null>(null);
  const [done, setDone] = useState("");
  const begin = useLatest();
  const load = useCallback(() => {
    const latest = begin();
    setError(null);
    client.call("invites").then(
      (r) => {
        if (latest()) {
          setInvites(r.invites);
          setLinks(r.links ?? null);
        }
      },
      (e: unknown) => {
        if (!latest()) return;
        setInvites(null);
        setError(e);
      },
    );
  }, [client, begin]);
  useEffect(load, [load]);
  // undefined until they are read; null when they can't be: the form is there then, and the server says what is missing.
  const [signin, setSignin] = useState<SigninSettings | null>();
  useEffect(() => void client.call("signin-settings").then(setSignin, () => setSignin(null)), [client]);
  const ssoOnly = !!signin?.sso?.on && !!signin.sso.only;
  const canInvite = signin === null || (!!signin?.mail_ready && signin.email_link && !ssoOnly);
  const update = useAction(async (i: Invite, resend: boolean) => {
    setDone("");
    const same = { email: i.email, role: i.role };
    try {
      if (resend && (await askServerHas(client, "invite-resend"))) {
        // In one step: a refusal leaves the old invite as it is.
        setSent({ invite: await client.call("invite-create", { body: { ...same, resends: i.id } }), resent: true });
        return;
      }
      // On an older server, revoke first, then make the new one: a failure leaves no live link rather than two, and an
      // invite already accepted or revoked elsewhere stops here (404) instead of minting a fresh one.
      await client.call("invite-revoke", { params: { id: i.id } });
      setSent((last) => (last?.invite.id === i.id ? null : last));
      if (!resend) {
        setDone(`Revoked the invite to ${i.email}`);
        return;
      }
      try {
        setSent({ invite: await client.call("invite-create", { body: same }), resent: true });
      } catch (e) {
        throw new PlainError(`The old invite to ${i.email} is revoked, but a new one couldn't be made: ${errorLine(e)}`, { cause: e });
      }
    } finally {
      load();
    }
  });
  const linkError = links === undefined && !sent ? error : null;
  return (
    <>
      {links !== null && <MemberLinks links={links} load={load} enabled={!ssoOnly} error={linkError} />}
      <section className="set-section" aria-labelledby="invite-new-title">
        <h2 id="invite-new-title" className="set-lbl">
          Invite by email
        </h2>
        <div className="set-cells">
          <div className="set-form">
            {signin === undefined ? (
              <p>Loading…</p>
            ) : signin && !signin.mail_ready ? (
              <EmailSetup />
            ) : ssoOnly ? (
              <p>
                Everyone but the owner signs in through company SSO. Under <Link to="/admin/signin">Sign-up and sign-in</Link>, open Company
                SSO and turn SSO only off
                {signin?.email_link ? "" : ", then turn Email code on"}. Then invite people here.
              </p>
            ) : !canInvite ? (
              <p>
                Email code is off. Turn it on under <Link to="/admin/signin">Sign-up and sign-in</Link>, then invite people here.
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
      <section hidden={!!linkError} aria-labelledby="invites-title">
        <h2 id="invites-title" className="set-lbl">
          Pending
        </h2>
        {sent && <InviteReceipt key={sent.invite.id} {...sent} />}
        {done && (
          <p className="set-hint" role="status">
            {done}
          </p>
        )}
        {!linkError && <ErrorText error={error} onRetry={load} />}
        {!error && invites === null && <p className="set-hint">Loading…</p>}
        {invites && (
          <ul className="set-cells" aria-label="Pending invites">
            {invites.map((i) => (
              <li key={i.id} className="set-cell set-request">
                <span className="set-tx">
                  <span className="set-ink">{i.email}</span>
                  <small>
                    {i.role === "admin" ? "Admin" : "Member"} · invited by {i.invited_by} {dayLabel(i.created_at)} ·{" "}
                    {i.ended ? "Ended" : `expires ${inviteExpiry(i.expires_at)}`}
                  </small>
                </span>
                {/* An admin's invite is the owner's to resend or cancel (as an admin's account is). */}
                {(owner || i.role !== "admin") && (
                  <span className="set-actions">
                    {/* An older server ends the old invite before it makes the new one, so it is offered only when a new one can be made. */}
                    {canInvite && (
                      <Button
                        variant="link"
                        disabled={update.busy}
                        onClick={() => void update.run(i, true)}
                        aria-label={`Resend the invite to ${i.email}`}
                      >
                        Resend
                      </Button>
                    )}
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
