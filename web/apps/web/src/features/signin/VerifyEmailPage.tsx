import { useEffect, useRef, useState } from "react";
import { linkToken } from "@cadenza/app-state";
import { ApiError } from "@cadenza/app-transport";
import { ErrorText, Logo } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";

const VERIFY_PATH = "/account/verify-email";
const TOKEN_STORAGE = "cadenza.verifyEmailToken";

/**
 * /account/verify-email#token=…: proves a pending email address while signed
 * in to that account. The token travels in the fragment, so it never reaches
 * a server log; it is used once, and kept in sessionStorage while the person
 * signs in and comes back to this page.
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
      setError(new Error("This verification link has no code. Ask for a new one from Settings."));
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
  const signOut = async () => {
    setSigningOut(true);
    try {
      await client.call("logout");
    } catch {
      // Signed out here either way.
    }
    if (tokenRef.current) sessionStorage.setItem(TOKEN_STORAGE, tokenRef.current);
    go(`/signin?return=${encodeURIComponent(VERIFY_PATH)}`);
  };
  return (
    <div className="auth card signin">
      <span className="brand">
        <Logo size={28} />
        Cadenza
      </span>
      <h1>
        {needsSignIn
          ? "Sign in to verify your email"
          : done
            ? "Email verified"
            : error !== null
              ? "Couldn't verify this email"
              : "Verifying your email…"}
      </h1>
      {done && (
        <>
          <p>Your email address is verified. Sign-in links and shares will now reach it.</p>
          <a className="button wide" href="/">
            Open Cadenza
          </a>
        </>
      )}
      {needsSignIn && (
        <>
          <p>
            This link verifies the email for the account signed in to it. Sign in to that account, and open the link in the browser where
            you're signed in.
          </p>
          <a className="button wide" href={`/signin?return=${encodeURIComponent(VERIFY_PATH)}`}>
            Sign in
          </a>
        </>
      )}
      {wrongAccount && (
        <button className="primary wide" disabled={signingOut} onClick={() => void signOut()}>
          Sign out and continue
        </button>
      )}
      <ErrorText error={error} />
      {error !== null && (
        <a className="button wide" href="/">
          Back to Cadenza
        </a>
      )}
    </div>
  );
}
