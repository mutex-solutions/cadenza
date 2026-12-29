import { ApiError, PlainError } from "@cadenza/app-transport";
import { useEffect, useRef, useState } from "react";
import { linkToken } from "@cadenza/app-state";
import { AuthPage, ErrorText } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { JoinMember } from "./JoinMember.tsx";
import { takeReturn } from "./returnPath.ts";
import { cookieDropped } from "./twoAddresses.ts";

/**
 * What went wrong, with what to do about it. The server's advice names the code in the email, and the email an invite
 * sends has only the link.
 */
function said(error: unknown, invited: boolean): unknown {
  if (!invited || !(error instanceof ApiError) || !error.unauthorized || !error.fix) return error;
  return new ApiError(error.kind, error.message, error.status, "open it in the browser where you asked, or request a new link");
}

/**
 * /signin/email#token=…: finishes an emailed link. The token is in the fragment, so it never reaches a server
 * log; it is used once.
 */
export function EmailLinkPage({ onDone, go = (u) => location.assign(u) }: { onDone: () => void; go?: (url: string) => void }) {
  const { client } = useServices();
  const [error, setError] = useState<unknown>(null);
  const [invite, setInvite] = useState<string | null>(null);
  const [join, setJoin] = useState("");
  const started = useRef(false);
  useEffect(() => {
    if (started.current) return;
    started.current = true;
    const params = new URLSearchParams(location.hash.replace(/^#/, ""));
    const token = linkToken(location.hash);
    const inviteToken = params.get("invite");
    history.replaceState(null, "", "/");
    if (inviteToken && /^[A-Za-z0-9_-]+$/.test(inviteToken)) setInvite(inviteToken);
    if (!token) {
      setError(new PlainError("This link has no sign-in code. Ask for a new link."));
      return;
    }
    if (token.startsWith("cz_join_")) {
      setJoin(token);
      return;
    }
    client.call("email-link-finish", { body: { token } }).then(async () => {
      const returnTo = takeReturn();
      if (returnTo && !(await cookieDropped(client))) go(returnTo);
      else onDone();
    }, setError);
  }, [client, go, onDone]);
  if (join) return <JoinMember token={join} onDone={onDone} />;
  const newLink = invite ? `${client.baseUrl}/invite/${encodeURIComponent(invite)}` : null;
  return (
    <AuthPage title={error !== null ? "Couldn't sign you in" : "Signing you in…"}>
      <ErrorText error={said(error, invite !== null)} />
      {error !== null &&
        (newLink ? (
          <a className="btn pri block auth-act" href={newLink}>
            Request a new link
          </a>
        ) : (
          <a className="btn pri block auth-act" href="/signin">
            Back to sign in
          </a>
        ))}
    </AuthPage>
  );
}
