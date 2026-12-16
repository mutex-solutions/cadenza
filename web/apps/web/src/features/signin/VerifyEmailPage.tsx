import { useEffect, useRef, useState } from "react";
import { linkToken } from "@cadenza/app-state";
import { ApiError } from "@cadenza/app-transport";
import { ErrorText, Logo } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";

/**
 * /account/verify-email#token=…: proves a pending email address while signed
 * in to that account. The token travels in the fragment, so it never reaches
 * a server log; it is used once.
 */
export function VerifyEmailPage() {
  const { client } = useServices();
  const [error, setError] = useState<unknown>(null);
  const [done, setDone] = useState(false);
  const [needsSignIn, setNeedsSignIn] = useState(false);
  const started = useRef(false);
  useEffect(() => {
    if (started.current) return;
    started.current = true;
    const token = linkToken(location.hash);
    history.replaceState(null, "", location.pathname);
    if (!token) {
      setError(new Error("This verification link has no code. Ask for a new one from Settings."));
      return;
    }
    client.call("email-verify", { body: { token } }).then(
      () => setDone(true),
      (e: unknown) => {
        if (e instanceof ApiError && e.unauthorized && e.message === "no credentials") setNeedsSignIn(true);
        else setError(e);
      },
    );
  }, [client]);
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
            This link verifies the email for the account signed in to it. Sign in to that account on this server, then open the link again.
          </p>
          <a className="button wide" href="/signin">
            Sign in
          </a>
        </>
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
