import { useState, type FormEvent } from "react";
import { looksLikeEmail, needsFreshSignIn, signInAgain } from "@cadenza/app-state";
import type { Me } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { Button, ErrorText, TextField, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { StoppedInvites } from "./StoppedInvites.tsx";

const T = S.accountEmail;

/**
 * Settings → Account → Email: the address sign-in codes and shares go to, and changing it. A new address waits
 * until its emailed link is opened; the old one keeps working until then. Changing it needs a sign-in from the
 * last 10 minutes; when it is older, the panel offers Sign in again.
 */
export function AccountEmailPanel({
  me,
  onChanged,
  go = (url) => location.assign(url),
}: {
  me: Me | null;
  onChanged: () => void;
  go?: (url: string) => void;
}) {
  const { client } = useServices();
  const [editing, setEditing] = useState(false);
  const [typed, setTyped] = useState("");
  const [bad, setBad] = useState(false);
  const [done, setDone] = useState("");
  const [stale, setStale] = useState(false);
  // Runs a change, noting when the server wants a fresh sign-in first.
  const guarded = async (change: () => Promise<unknown>) => {
    setStale(false);
    setDone("");
    try {
      await change();
    } catch (e) {
      setStale(needsFreshSignIn(e));
      throw e;
    }
  };
  const change = useAction((addr: string) =>
    guarded(async () => {
      await client.call("email-address", { body: { email: addr } });
      setEditing(false);
      setTyped("");
      setDone(T.sent(addr));
      onChanged();
    }),
  );
  const resend = useAction(() =>
    guarded(async () => {
      await client.call("email-verify-resend");
      setDone(T.resent(me?.pending_email ?? ""));
    }),
  );
  // Setting the current address again drops the pending one.
  const keep = useAction(() =>
    guarded(async () => {
      await client.call("email-address", { body: { email: me?.email ?? "" } });
      setDone(T.cancelled(me?.email ?? ""));
      onChanged();
    }),
  );
  if (!me) return null;
  const submit = (e: FormEvent) => {
    e.preventDefault();
    const addr = typed.trim();
    setBad(!looksLikeEmail(addr));
    if (looksLikeEmail(addr)) void change.run(addr);
  };
  return (
    <section className="set-section" aria-labelledby="account-email-title">
      <h2 id="account-email-title" className="set-lbl">
        {T.title}
      </h2>
      <ul className="set-cells">
        <li className="set-cell">
          <span className="set-tx">
            <span className="set-ink">{me.email || T.none}</span>
            <small>{T.use}</small>
          </span>
          {!editing && (
            <button type="button" className="set-link" onClick={() => setEditing(true)}>
              {me.email ? T.change : T.add}
            </button>
          )}
        </li>
        {editing && (
          <li>
            <form className="set-form" onSubmit={submit} aria-label={me.email ? T.change : T.add} noValidate>
              <TextField
                label={T.field}
                type="email"
                autoComplete="email"
                value={typed}
                onChange={(e) => setTyped(e.target.value)}
                error={bad ? S.onboarding.badEmail : undefined}
                hint={T.hint}
              />
              <div className="set-row">
                <Button type="submit" variant="pri" disabled={change.busy}>
                  {T.send}
                </Button>
                <Button
                  onClick={() => {
                    setEditing(false);
                    setTyped("");
                    setBad(false);
                  }}
                >
                  Cancel
                </Button>
              </div>
            </form>
          </li>
        )}
        {me.email && <StoppedInvites me={me} />}
        {me.pending_email && (
          <li className="set-cell set-request">
            <span className="set-tx">
              <span className="set-wrap">{T.waiting(me.pending_email)}</span>
              <small>{T.waitingNote(me.email)}</small>
            </span>
            <span className="set-actions">
              <button type="button" className="set-link" onClick={() => void resend.run()} disabled={resend.busy}>
                {T.resend}
              </button>
              {me.email && (
                <button type="button" className="set-link" onClick={() => void keep.run()} disabled={keep.busy}>
                  {T.cancel}
                </button>
              )}
            </span>
          </li>
        )}
      </ul>
      {done && (
        <p className="set-note" role="status">
          {done}
        </p>
      )}
      {stale ? (
        <p className="set-note">
          {T.stale}{" "}
          <Button variant="link" onClick={() => void signInAgain(client, go, location.pathname)}>
            {T.signInAgain}
          </Button>
        </p>
      ) : (
        <ErrorText error={change.error ?? resend.error ?? keep.error} />
      )}
    </section>
  );
}
