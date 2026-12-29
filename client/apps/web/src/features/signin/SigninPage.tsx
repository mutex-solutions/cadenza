import { useEffect, useState } from "react";
import { readVersion, signinButtons } from "@cadenza/app-state";
import { appRequest } from "@cadenza/app-state/web";
import { S } from "@cadenza/strings";
import type { Output } from "@cadenza/app-transport";
import type { SigninMethods } from "@cadenza/app-transport/api";
import { AuthPage, Button, ErrorText, Icon, useAction } from "@cadenza/ui-web";
import { passkeyUsedPref } from "../../app/prefs.ts";
import { useServices } from "../../app/services.tsx";
import { ConnectBrowser } from "./ConnectBrowser.tsx";
import { AppConsent } from "./AppConsent.tsx";
import { EmailForm } from "./EmailForm.tsx";
import { failedWords } from "./failedWords.ts";
import { OwnerSignin } from "./OwnerSignin.tsx";
import { CodeForm } from "./CodeForm.tsx";
import { PasswordForm } from "./PasswordForm.tsx";
import { rememberReturn, safeReturn } from "./returnPath.ts";
import { cookieDropped, twoAddresses } from "./twoAddresses.ts";
import { getPasskey } from "./webauthn.ts";
import { onServerComputer } from "./where.ts";

export interface SigninProps {
  /** Called once signed in (and no app was waiting for the sign-in). */
  onDone: () => void;
  /** Another number when the server answers again: what the page could not ask it before is asked then. */
  back?: number;
  /** The server accepted a sign-in here and then knew nobody. */
  dropped?: boolean;
  /** Where the browser goes next (SSO, an app); tests pass a fake. */
  go?: (url: string) => void;
  /** Whether this page is open on the server's own computer; tests set it. */
  here?: boolean;
}

/**
 * The sign-in page leads with what can work for this person: on a Local server from another computer, connecting
 * this browser by code; on a Public server, the emailed code, unless this browser used a passkey before; else the
 * passkey, which a Local server offers only once its owner has one.
 */
export function SigninPage({ onDone, back = 0, dropped, go = (u) => location.assign(u), here = onServerComputer() }: SigninProps) {
  const { client } = useServices();
  const [methods, setMethods] = useState<SigninMethods | null>(null);
  const [say, setSay] = useState("");
  const [loadError, setLoadError] = useState<unknown>(null);
  const [consenting, setConsenting] = useState(false);
  // While the owner is unclaimed, the owner address's first sign-in makes the
  // owner: the email form asks for the terms then, when the server has any.
  const [claimTerms, setClaimTerms] = useState<Output<"version">["legal"]>();
  const [openSignup, setOpenSignup] = useState(false);
  // A server nobody has signed in to yet: no passkey, recovery code, signed-in device or admin exists.
  const [fresh, setFresh] = useState(false);
  const [local, setLocal] = useState(false);
  const passkeyUsed = passkeyUsedPref.use();
  // Whether the server said its mode yet, so a Local server never flashes the Public option.
  const [modeKnown, setModeKnown] = useState(false);
  const callbackError = failedWords(location.search);
  const returnTo = safeReturn(location.search);
  useEffect(() => {
    client.call("signin-methods").then((m) => {
      setMethods(m);
      setLoadError(null);
    }, setLoadError);
    readVersion(client).then(
      (v) => {
        const open = v.signup === "open";
        setLocal(v.mode === "local");
        setModeKnown(true);
        setOpenSignup(open);
        setFresh(!!v.owner_unclaimed && !open && v.mode !== "local");
        // A new account accepts the terms: the unclaimed owner, or anyone when sign-up is open.
        setClaimTerms((v.owner_unclaimed || open) && v.legal?.terms_version ? v.legal : undefined);
      },
      () => {
        setLocal(false);
        setModeKnown(true);
        setClaimTerms(undefined);
      },
    );
  }, [client, back]);

  const finish = async () => {
    rememberReturn(undefined);
    const app = appRequest(location.search);
    if ((app || returnTo) && (await cookieDropped(client))) return onDone();
    // An app waiting for this sign-in gets its code only after the person
    // confirms, even when they just signed in themselves.
    if (app) {
      setConsenting(true);
      return;
    }
    if (returnTo) {
      go(returnTo);
      return;
    }
    onDone();
  };
  const done = () => void finish();
  const passkey = useAction(async () => {
    setSay("Your device asks for your fingerprint, face or PIN…");
    const start = await client.call("passkey-login-start");
    const response = await getPasskey(start.options);
    await client.call("passkey-login-finish", { body: { ceremony_id: start.ceremony_id, response } });
    passkeyUsedPref.set(true);
    await finish();
  });
  const sso = useAction(async () => {
    rememberReturn(undefined);
    const back = appRequest(location.search) ? "/signin" + location.search : (returnTo ?? "/signin");
    const out = await client.call("sso-start", { body: { return: back } });
    go(out.url);
  });

  const offered = methods ? signinButtons(methods) : null;
  // Passkeys need a secure page (https or this computer); a browser elsewhere on the network can't use them.
  const insecure = window.isSecureContext === false && location.protocol === "http:" && !here;
  const b = offered && (insecure || fresh) ? { ...offered, passkey: false } : offered;
  const ssoOnly = !!b?.sso && !!methods?.sso_only;
  if (consenting) return <AppConsent go={go} onCancel={onDone} />;
  const none = !!b && !b.passkey && !b.sso && !b.email && !b.password;
  // Away from the server, keep code approval first even when the owner allows passwords at home.
  const connectFirst = !!b && local && !here;
  const connect = !!b && (connectFirst || none || (local && !b.passkey && !b.password));
  const emailFirst = !!b?.email && !local && !b.sso && !passkeyUsed;
  const pairing = new URLSearchParams(location.search).has("pair") || !!returnTo?.includes("pair=");
  const passkeyButton = b?.passkey && (
    <Button
      variant={emailFirst || connectFirst ? undefined : "pri"}
      block
      icon={<Icon name="passkey" size={18} />}
      busy={passkey.busy}
      onClick={() => void passkey.run()}
    >
      Continue with a passkey
    </Button>
  );
  const emailForm = b?.email && (
    <EmailForm returnTo={returnTo} legal={claimTerms} primary={emailFirst || (!connectFirst && !b.passkey && !b.sso)} onDone={done} />
  );
  const others = b && (b.passkey || b.sso) && (b.email || b.password);
  return (
    <AuthPage
      title={openSignup ? "Sign in or create an account" : "Sign in"}
      fine={
        <p>
          {b?.email && !openSignup && "No code? This email may not have an account here. "}
          {!local && !fresh && !openSignup && "Trouble signing in? Ask your admin."}
        </p>
      }
    >
      {pairing && (
        <p className="msg" role="note">
          {connectFirst
            ? "A CLI is waiting for your approval. Connect this browser first. You'll see the CLI's code right after."
            : "A CLI is waiting for your approval. Sign in first. You'll see the CLI's code right after."}
        </p>
      )}
      {callbackError && (
        <p className="error" role="alert">
          {callbackError}
        </p>
      )}
      {dropped && twoAddresses(client) && (
        <p className="error" role="alert">
          {S.signin.noCookie}
        </p>
      )}
      <ErrorText error={loadError} />
      {connectFirst && <ConnectBrowser local onDone={done} />}
      {connectFirst && (b?.passkey || b?.email) && <div className="or">or</div>}
      {emailFirst && emailForm}
      {emailFirst && b?.passkey && <div className="or">or</div>}
      {passkeyButton}
      {b?.sso && (
        <Button block icon={<Icon name="lock" size={18} />} busy={sso.busy} onClick={() => void sso.run()}>
          Continue with {b.sso}
        </Button>
      )}
      <p className="msg" role="status" aria-live="polite">
        {passkey.busy ? say : ""}
      </p>
      <ErrorText error={passkey.error ?? sso.error} />
      {!emailFirst && !connectFirst && others && <div className="or">or</div>}
      {!emailFirst && emailForm}
      {b?.password && <PasswordForm folded={!!(b.email || b.passkey || b.sso)} onDone={done} onSecondFactor={() => void passkey.run()} />}
      {b && !ssoOnly && !fresh && <CodeForm onDone={done} />}
      {connect && !connectFirst && <ConnectBrowser local onDone={done} />}
      {b && modeKnown && !local && !connect && !fresh && <ConnectBrowser local={false} onDone={done} />}
      {ssoOnly && (
        <OwnerSignin
          sso={b.sso ?? ""}
          returnTo={returnTo}
          legal={claimTerms}
          passkey={{ canUse: !insecure && !fresh, busy: passkey.busy, run: () => void passkey.run() }}
          onDone={done}
        />
      )}
    </AuthPage>
  );
}
