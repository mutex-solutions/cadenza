import { useCallback, useEffect, useState } from "react";
import type { SigninSettings, SigninSettingsChange } from "@cadenza/app-transport/api";
import { ErrorText, Icon, SwitchRow, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { changeSigninSettings } from "./changeSigninSettings.ts";
import { SSOSheet } from "./SSOSheet.tsx";

/** The ways to sign in with a switch of their own. */
type Method = "passkey" | "email_link" | "password";

/** One line about company SSO, as the row shows it. */
function ssoLine(s: SigninSettings): string {
  const sso = s.sso;
  if (!sso?.on) return "Off. Keycloak, Authentik, Okta, Entra ID, Google Workspace";
  return [sso.name, ...(sso.domains ?? []), sso.only ? "SSO only" : ""].filter(Boolean).join(" · ");
}

/** A passkey can be switched on but unavailable on this server. */
function ownersWays(s: SigninSettings, methods?: readonly string[]): string {
  const ways = [
    s.mail_ready && s.email_link && "an email code",
    s.passkey && methods?.includes("passkey") && "a passkey",
    s.sso?.on && "company SSO",
  ];
  const open = ways.filter(Boolean).join(" or ");
  return open && ` The owner signs in with ${open}.`;
}

/** The password row's hint: an owner set up by email has none until one is set on the server. */
function passwordHint(s: SigninSettings, methods?: readonly string[]): string {
  if (s.sso?.on && s.sso.only) return "Off for members. They sign in through company SSO.";
  const noPasskeys = "it needs a passkey too, and passkeys are off";
  if (!s.owner_password) {
    if (!s.password) return `Off.${ownersWays(s, methods)}`;
    return s.passkey
      ? "On, but the owner has no password. Set one on the server (cadenza-server owner reset-password); it needs a passkey too."
      : `On, but ${noPasskeys}: no one can sign in with it.`;
  }
  if (s.password) {
    if (s.owner_password_only) return "On. The owner's own password works alone until the owner adds a passkey.";
    return s.passkey ? "On. It needs a passkey too." : `On, but ${noPasskeys}: no one can sign in with it.`;
  }
  if (s.owner_password_only) return "Off for everyone, but the owner's own password still works alone until the owner adds a passkey.";
  return s.passkey ? "Off. When on, it needs a passkey too." : `Off. When on, ${noPasskeys}.`;
}

/** Admin → Sign-in: which ways in this server offers. */
export function SigninMethodsPanel({
  methods,
  onChanged,
  onSettings,
}: {
  methods?: readonly string[] | undefined;
  onChanged?: () => void;
  onSettings?: (s: SigninSettings) => void;
}) {
  const { client } = useServices();
  const [s, setS] = useState<SigninSettings | null>(null);
  const [editing, setEditing] = useState(false);
  const [loadError, setLoadError] = useState<unknown>(null);
  const load = useCallback(() => {
    setLoadError(null);
    client.call("signin-settings").then(setS, setLoadError);
  }, [client]);
  useEffect(load, [load]);
  useEffect(() => {
    if (s) onSettings?.(s);
  }, [s, onSettings]);
  const [pressed, setPressed] = useState<Method>();
  const save = useAction(async (change: SigninSettingsChange) => {
    setS(await changeSigninSettings(client, change));
    onChanged?.();
  });
  const flip = (method: Method) => {
    setPressed(method);
    void save.run({ [method]: !s?.[method] });
  };
  // Beside the switch that didn't change.
  const refused = (method: Method) => pressed === method && <ErrorText error={save.error} />;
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
            hint={
              only
                ? "Members can't sign in with a passkey while company SSO is required."
                : "The safest way to sign in. You get recovery codes when you add your first one."
            }
            on={s.passkey}
            disabled={save.busy}
            onToggle={() => flip("passkey")}
          />
          {refused("passkey")}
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
            onToggle={() => flip("email_link")}
          />
          {refused("email_link")}
          <SwitchRow
            label="Password"
            hint={passwordHint(s, methods)}
            on={s.password && !only}
            disabled={only || save.busy}
            onToggle={() => flip("password")}
          />
          {refused("password")}
          <a className="cell" href="/signin/preview" target="_blank" rel="noopener">
            <span className="tx">Preview the sign-in page</span>
            <span className="set-chev" aria-hidden="true">
              <Icon name="chev" size={18} />
            </span>
          </a>
        </div>
      )}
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
