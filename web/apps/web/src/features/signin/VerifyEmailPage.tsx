import { useEffect, useRef, useState } from "react";
import { linkToken } from "@cadenza/app-state";
import { ErrorText, Logo } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";

/**
 * /account/verify-email#token=…: proves a pending email address. The token
 * travels in the fragment, so it never reaches a server log; it is used once.
 */
export function VerifyEmailPage() {
  const { client } = useServices();
  const [error, setError] = useState<unknown>(null);
  const [done, setDone] = useState(false);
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
    client.call("email-verify", { body: { token } }).then(() => setDone(true), setError);
  }, [client]);
  return (
    <div className="auth card signin">
      <span className="brand">
        <Logo size={28} />
        Cadenza
      </span>
      <h1>{done ? "Email verified" : error !== null ? "Couldn't verify this email" : "Verifying your email…"}</h1>
      {done && (
        <>
          <p>Your email address is verified. Sign-in links and shares will now reach it.</p>
          <a className="button wide" href="/">
            Open Cadenza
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
