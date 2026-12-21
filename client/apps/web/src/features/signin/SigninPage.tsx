import { useEffect, useState } from "react";
import { appRequest, signinButtons } from "@cadenza/app-state";
import type { Output } from "@cadenza/app-transport";
import type { SigninMethods } from "@cadenza/app-transport/api";
import { AuthPage, Button, ErrorText, Icon, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { ConnectBrowser } from "./ConnectBrowser.tsx";
import { AppConsent } from "./AppConsent.tsx";
import { EmailForm } from "./EmailForm.tsx";
import { CodeForm } from "./CodeForm.tsx";
import { PasswordForm } from "./PasswordForm.tsx";
import { rememberReturn, safeReturn } from "./returnPath.ts";
import { getPasskey } from "./webauthn.ts";

export interface SigninProps {
  /** Called once signed in (and no app was waiting for the sign-in). */
  onDone: () => void;
  /** Where the browser goes next (SSO, an app); tests pass a fake. */
  go?: (url: string) => void;
}

/** The sign-in page: passkey first, then company SSO, then the emailed code. */
export function SigninPage({ onDone, go = (u) => location.assign(u) }: SigninProps) {
  const { client } = useServices();
  const [methods, setMethods] = useState<SigninMethods | null>(null);
  const [say, setSay] = useState("");
  const [loadError, setLoadError] = useState<unknown>(null);
  const [consenting, setConsenting] = useState(false);
  // While the owner is unclaimed, the owner address's first sign-in makes the
  // owner: the email form asks for the terms then, when the server has any.
  const [claimTerms, setClaimTerms] = useState<Output<"version">["legal"]>();
  const [openSignup, setOpenSignup] = useState(false);
  // null until the server says its mode, so a Local mode server never flashes the other mode's option.
  const [local, setLocal] = useState<boolean | null>(null);
  const callbackError = new URLSearchParams(location.search).get("error");
  const returnTo = safeReturn(location.search);
  useEffect(() => {
    client.call("signin-methods").then(setMethods, setLoadError);
    client.call("version").then(
      (v) => {
        const open = v.signup === "open";
        setLocal(v.mode === "local");
        setOpenSignup(open);
        // A new account accepts the terms: the unclaimed owner, or anyone when sign-up is open.
        setClaimTerms((v.owner_unclaimed || open) && v.legal?.terms_version ? v.legal : undefined);
      },
      () => {
        setLocal(false);
        setClaimTerms(undefined);
      },
    );
  }, [client]);

  const finish = () => {
    rememberReturn(undefined);
    // An app waiting for this sign-in gets its code only after the person
    // confirms, even when they just signed in themselves.
    if (appRequest(location.search)) {
      setConsenting(true);
      return;
    }
    if (returnTo) {
      go(returnTo);
      return;
    }
    onDone();
  };
  const passkey = useAction(async () => {
    setSay("Your device asks for your fingerprint, face or PIN…");
    const start = await client.call("passkey-login-start");
    const response = await getPasskey(start.options);
    await client.call("passkey-login-finish", { body: { ceremony_id: start.ceremony_id, response } });
    finish();
  });
  const sso = useAction(async () => {
    rememberReturn(undefined);
    const back = appRequest(location.search) ? "/signin" + location.search : (returnTo ?? "/signin");
    const out = await client.call("sso-start", { body: { return: back } });
    go(out.url);
  });

  const offered = methods ? signinButtons(methods) : null;
  // Passkeys need a secure page (https or this computer); a browser elsewhere on the network can't use them.
  const insecure =
    window.isSecureContext === false && location.protocol === "http:" && !["localhost", "127.0.0.1"].includes(location.hostname);
  const b = offered && insecure ? { ...offered, passkey: false } : offered;
  if (consenting) return <AppConsent go={go} onCancel={onDone} />;
  const others = b && (b.passkey || b.sso) && (b.email || b.password);
  return (
    <AuthPage
      title={openSignup ? "Sign in or create an account" : "Sign in"}
      fine={
        <p>
          {b?.email && "The code works once, for 10 minutes, on this screen. We never say whether an account exists. "}
          Trouble signing in? Ask your admin.
        </p>
      }
    >
      {callbackError && (
        <p className="error" role="alert">
          {callbackError}
        </p>
      )}
      <ErrorText error={loadError} />
      {b?.passkey && (
        <Button variant="pri" block icon={<Icon name="passkey" size={18} />} busy={passkey.busy} onClick={() => void passkey.run()}>
          Continue with a passkey
        </Button>
      )}
      {b?.sso && (
        <Button block icon={<Icon name="lock" size={18} />} busy={sso.busy} onClick={() => void sso.run()}>
          Continue with {b.sso}
        </Button>
      )}
      <ErrorText error={passkey.error ?? sso.error} />
      {others && <div className="or">or</div>}
      {b?.email && <EmailForm returnTo={returnTo} legal={claimTerms} primary={!b.passkey && !b.sso} onDone={finish} />}
      {b?.password && <PasswordForm folded={!!(b.email || b.passkey || b.sso)} onDone={finish} onSecondFactor={() => void passkey.run()} />}
      {b && !methods?.sso_only && <CodeForm onDone={finish} />}
      <p className="msg" role="status" aria-live="polite">
        {passkey.busy ? say : ""}
      </p>
      {b && local !== null && <ConnectBrowser local={local || (!b.passkey && !b.sso && !b.email && !b.password)} onDone={finish} />}
    </AuthPage>
  );
}
