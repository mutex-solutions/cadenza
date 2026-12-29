import { useEffect, useState } from "react";
import type { Me } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { ErrorText, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";

const T = S.accountEmail;

/**
 * The line under your email while it takes no invites, with the way back. Asked again whenever me is; a server that
 * doesn't know the question has no line. Once allowed again the line says so in its place: the rows below stay where they
 * are, and a second click opens none of them.
 */
export function StoppedInvites({ me }: { me: Me }) {
  const { client } = useServices();
  const [email, setEmail] = useState("");
  const [allowed, setAllowed] = useState("");
  useEffect(() => {
    let current = true;
    client.call("invites-stopped").then(
      (r) => current && setEmail(r.email ?? ""),
      () => undefined,
    );
    return () => {
      current = false;
    };
  }, [client, me]);
  const allow = useAction(async () => {
    await client.call("invites-allow", { body: { email } });
    setEmail("");
    setAllowed(email);
  });
  const stopped = !!email && email === me.email;
  if (!stopped && (!allowed || allowed !== me.email)) return null;
  return (
    <li className="set-cell">
      <span className="set-tx">
        {stopped ? (
          <span className="set-ink">{T.invitesStopped}</span>
        ) : (
          <span className="set-ink" role="status">
            {T.invitesAllowed(allowed)}
          </span>
        )}
        <ErrorText error={allow.error} />
      </span>
      <button
        type="button"
        className="set-link"
        style={stopped ? undefined : { visibility: "hidden" }}
        onClick={() => void allow.run()}
        disabled={allow.busy || !stopped}
      >
        {T.allowInvites}
      </button>
    </li>
  );
}
