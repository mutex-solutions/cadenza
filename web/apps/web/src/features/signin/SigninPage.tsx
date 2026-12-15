import { useEffect, useState } from "react";
import { signinButtons } from "@cadenza/app-state";
import type { SigninMethods } from "@cadenza/app-transport/api";
import { useServices } from "../../app/services.tsx";
import { ErrorText } from "../../components/ErrorText.tsx";
import { Logo } from "../../components/Icon.tsx";
import { useAction } from "../../lib/useAsync.ts";
import { EmailForm } from "./EmailForm.tsx";
import { CodeForm } from "./CodeForm.tsx";
import { PasswordForm } from "./PasswordForm.tsx";
import { getPasskey, handOffToApp } from "./webauthn.ts";

export interface SigninProps {
  /** Called once signed in (and no app was waiting for the sign-in). */
  onDone: () => void;
  /** Where the browser goes next (SSO, an app); tests pass a fake. */
  go?: (url: string) => void;
}

/** The sign-in page: passkey first, then company SSO, then the email link (ADR-0015). */
export function SigninPage({ onDone, go = (u) => location.assign(u) }: SigninProps) {
  const { client } = useServices();
  const [methods, setMethods] = useState<SigninMethods | null>(null);
  const [say, setSay] = useState("");
  const [loadError, setLoadError] = useState<unknown>(null);
  const callbackError = new URLSearchParams(location.search).get("error");
  useEffect(() => {
    client.call("signin-methods").then(setMethods, setLoadError);
  }, [client]);

  const finish = async () => {
    if (!(await handOffToApp(client, location.search, go))) onDone();
  };
  const passkey = useAction(async () => {
    setSay("Your device asks for your fingerprint, face or PIN…");
    const start = await client.call("passkey-login-start");
    const response = await getPasskey(start.options);
    await client.call("passkey-login-finish", { body: { ceremony_id: start.ceremony_id, response } });
    await finish();
  });
  const sso = useAction(async () => {
    const out = await client.call("sso-start", { body: { return: "/" + location.search } });
    go(out.url);
  });

  const b = methods ? signinButtons(methods) : null;
  return (
    <main className="auth card signin">
      <span className="brand">
        <Logo size={28} />
        Cadenza
      </span>
      <h1>Sign in</h1>
      <p className="muted small">{location.host}</p>
      {callbackError && (
        <p className="error" role="alert">
          {callbackError}
        </p>
      )}
      <ErrorText error={loadError} />
      {b?.passkey && (
        <button className="primary wide" onClick={() => void passkey.run()} disabled={passkey.busy}>
          Continue with a passkey
        </button>
      )}
      {b?.sso && (
        <button className="wide" onClick={() => void sso.run()} disabled={sso.busy}>
          Continue with {b.sso}
        </button>
      )}
      <ErrorText error={passkey.error ?? sso.error} />
      {b && (b.passkey || b.sso) && (b.email || b.password) && <div className="or">or</div>}
      {b?.email && <EmailForm />}
      {b?.password && <PasswordForm onDone={() => void finish()} onSecondFactor={() => void passkey.run()} />}
      {b && !methods?.sso_only && <CodeForm onDone={() => void finish()} />}
      <p className="msg" role="status" aria-live="polite">
        {passkey.busy ? say : ""}
      </p>
      <p className="fine small muted">
        The link works once, for 10 minutes, in this browser. We never say whether an account exists. Trouble signing in? Ask your admin.
      </p>
    </main>
  );
}
