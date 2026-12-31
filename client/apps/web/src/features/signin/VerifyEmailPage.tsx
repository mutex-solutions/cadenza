import { useEffect, useRef, useState } from "react";
import { linkToken } from "@cadenza/app-state";
import { ApiError, PlainError } from "@cadenza/app-transport";
import { AuthPage, Button, ErrorText } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { forgetWords } from "../../app/unsentWords.ts";
import { useAskSignOut } from "../../app/useAskSignOut.tsx";
import { onNewLink } from "./newLink.ts";

const VERIFY_PATH = "/account/verify-email";
const TOKEN_STORAGE = "cadenza.verifyEmailToken";

/**
 * /account/verify-email#token=…: proves a pending email address. The token is in the fragment so it never
 * reaches a server log; it is used once, and kept in sessionStorage while the person signs in.
 */
export function VerifyEmailPage({ go = (u) => location.assign(u) }: { go?: (url: string) => void } = {}) {
  const { client } = useServices();
  const [error, setError] = useState<unknown>(null);
  const [done, setDone] = useState(false);
  const [needsSignIn, setNeedsSignIn] = useState(false);
  const [wrongAccount, setWrongAccount] = useState(false);
  const [signingOut, setSigningOut] = useState(false);
  const tokenRef = useRef("");
  const started = useRef(false);
  useEffect(() => {
    if (started.current) return;
    started.current = true;
    const hashToken = linkToken(location.hash);
    const token = hashToken ?? sessionStorage.getItem(TOKEN_STORAGE);
    history.replaceState(null, "", location.pathname);
    if (hashToken) sessionStorage.setItem(TOKEN_STORAGE, hashToken);
    if (!token) {
      setError(new PlainError("This verification link has no code. Ask for a new one from Settings."));
      return;
    }
    tokenRef.current = token;
    const finish = () => {
      sessionStorage.removeItem(TOKEN_STORAGE);
      setDone(true);
    };
    client.call("email-verify", { body: { token } }).then(finish, (e: unknown) => {
      if (e instanceof ApiError && e.status === 403 && e.kind === "forbidden") {
        sessionStorage.removeItem(TOKEN_STORAGE);
        setWrongAccount(true);
        setError(e);
        return;
      }
      if (e instanceof ApiError && e.status === 401 && e.kind === "unauthorized") {
        client.call("me").then(
          () => setError(e),
          (meError: unknown) => {
            if (meError instanceof ApiError && meError.status === 401 && meError.kind === "unauthorized") setNeedsSignIn(true);
            else setError(e);
          },
        );
        return;
      }
      setError(e);
    });
  }, [client]);
  useEffect(() => onNewLink(() => tokenRef.current), []);
  const signOut = async () => {
    setSigningOut(true);
    forgetWords();
    try {
      await client.call("logout");
    } catch {
      // Signed out here either way.
    }
    if (tokenRef.current) sessionStorage.setItem(TOKEN_STORAGE, tokenRef.current);
    go(`/signin?return=${encodeURIComponent(VERIFY_PATH)}`);
  };
  const leaving = useAskSignOut(signOut);
  return (
    <AuthPage
      title={
        needsSignIn
          ? "Sign in to verify your email"
          : done
            ? "Email verified"
            : error !== null
              ? "Couldn't verify this email"
              : "Verifying your email…"
      }
    >
      {done && (
        <>
          <p className="auth-lede">Your email address is verified. Sign-in codes and sharing emails will now reach it.</p>
          <a className="btn pri block auth-act" href="/">
            Open Cadenza
          </a>
        </>
      )}
      {needsSignIn && (
        <>
          <p className="auth-lede">
            This link verifies the email for the account signed in to it. Sign in to that account, and open the link in the browser where
            you're signed in.
          </p>
          <a className="btn pri block auth-act" href={`/signin?return=${encodeURIComponent(VERIFY_PATH)}`}>
            Sign in
          </a>
        </>
      )}
      {wrongAccount && (
        <Button variant="pri" block busy={signingOut} onClick={leaving.ask}>
          Sign out and continue
        </Button>
      )}
      {leaving.question}
      <ErrorText error={error} />
      {error !== null && (
        <a className="btn block auth-act" href="/">
          Back to Cadenza
        </a>
      )}
    </AuthPage>
  );
}
