import { useEffect, useRef, useState } from "react";
import { linkToken } from "@cadenza/app-state";
import { ErrorText, Logo } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { takeReturn } from "./returnPath.ts";

/**
 * /signin/email#token=…: finishes an emailed link in this browser. The token
 * is in the fragment, so it never reaches a server log; it is used once.
 */
export function EmailLinkPage({ onDone, go = (u) => location.assign(u) }: { onDone: () => void; go?: (url: string) => void }) {
  const { client } = useServices();
  const [error, setError] = useState<unknown>(null);
  const started = useRef(false);
  useEffect(() => {
    if (started.current) return;
    started.current = true;
    const token = linkToken(location.hash);
    history.replaceState(null, "", "/");
    if (!token) {
      setError(new Error("This link has no sign-in code. Ask for a new link."));
      return;
    }
    client.call("email-link-finish", { body: { token } }).then(() => {
      const returnTo = takeReturn();
      if (returnTo) go(returnTo);
      else onDone();
    }, setError);
  }, [client, go, onDone]);
  return (
    <main className="auth card signin">
      <span className="brand">
        <Logo size={28} />
        Cadenza
      </span>
      <h1>Signing you in…</h1>
      <ErrorText error={error} />
      {error !== null && (
        <a className="button wide" href="/signin">
          Back to sign in
        </a>
      )}
    </main>
  );
}
