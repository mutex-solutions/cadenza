import { useCallback, useEffect, useState } from "react";
import type { SigninSettings, SigninSettingsChange } from "@cadenza/app-transport/api";
import { ErrorText, Icon, SwitchRow, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { changeSigninSettings } from "./changeSigninSettings.ts";
import { SSOSheet } from "./SSOSheet.tsx";

/** One line about company SSO, as the row shows it. */
function ssoLine(s: SigninSettings): string {
  const sso = s.sso;
  if (!sso?.on) return "Off. Keycloak, Authentik, Okta, Entra ID, Google Workspace";
  return [sso.name, ...(sso.domains ?? []), sso.only ? "SSO only" : ""].filter(Boolean).join(" · ");
}

/** The password row's hint: an owner set up by email has none until one is set on the server. */
function passwordHint(s: SigninSettings): string {
  if (!s.owner_password)
    return s.password
      ? "On, but the owner has no password. Set one on the server (cadenza-server owner reset-password); it needs a passkey too."
      : "Off. The owner signs in with an email code or a passkey.";
  if (s.password) {
    if (s.owner_password_only) return "On. The owner's own password works alone until the owner adds a passkey.";
    return s.passkey ? "On. It needs a passkey too." : "On, but it needs a passkey too, and passkeys are off: no one can sign in with it.";
  }
  return s.owner_password_only
    ? "Off for everyone, but the owner's own password still works alone until the owner adds a passkey."
    : "Off. When on, it needs a passkey or a code too.";
}

/** Admin → Sign-in: which ways in this server offers. */
export function SigninMethodsPanel({ onChanged }: { onChanged?: () => void }) {
  const { client } = useServices();
  const [s, setS] = useState<SigninSettings | null>(null);
  const [editing, setEditing] = useState(false);
  const [loadError, setLoadError] = useState<unknown>(null);
  const load = useCallback(() => {
    setLoadError(null);
    client.call("signin-settings").then(setS, setLoadError);
  }, [client]);
  useEffect(load, [load]);
  const save = useAction(async (change: SigninSettingsChange) => {
    setS(await changeSigninSettings(client, change));
    onChanged?.();
  });
  const only = !!s?.sso?.on && !!s.sso.only;
  return (
    <section className="set-section" aria-labelledby="signin-title">
      <h2 id="signin-title" className="set-lbl">
        Sign-in
      </h2>
      <ErrorText error={loadError} onRetry={load} />
      {s && (
        <div className="set-cells">
          <SwitchRow
            label="Passkeys"
            hint="The safest way to sign in. You get recovery codes when you add your first one."
            on={s.passkey}
            disabled={save.busy}
            onToggle={() => void save.run({ passkey: !s.passkey })}
          />
          <button type="button" className="cell" onClick={() => setEditing(true)}>
            <span className="set-acc-badge" aria-hidden="true">
              <Icon name="key" size={14} />
            </span>
            <span className="tx">
              Company SSO
              <small>{ssoLine(s)}</small>
            </span>
            <span className="set-chev" aria-hidden="true">
              <Icon name="chev" size={18} />
            </span>
          </button>
          <SwitchRow
            label="Email code"
            hint={
              s.mail_ready
                ? "A one-time 6-digit code (and a link for the browser that asked), valid 10 minutes."
                : "Needs email set up on the server (CADENZA_SMTP_URL)."
            }
            on={s.email_link && !only}
            disabled={only || save.busy}
            onToggle={() => void save.run({ email_link: !s.email_link })}
          />
          <SwitchRow
            label="Password"
            hint={passwordHint(s)}
            on={s.password && !only}
            disabled={only || save.busy}
            onToggle={() => void save.run({ password: !s.password })}
          />
          <a className="cell" href="/signin/preview" target="_blank" rel="noopener">
            <span className="tx">Preview the sign-in page</span>
            <span className="set-chev" aria-hidden="true">
              <Icon name="chev" size={18} />
            </span>
          </a>
        </div>
      )}
      <ErrorText error={save.error} />
      {s && editing && (
        <SSOSheet
          settings={s}
          onSaved={(next) => {
            setS(next);
            onChanged?.();
            setEditing(false);
          }}
          onClose={() => setEditing(false)}
        />
      )}
    </section>
  );
}
