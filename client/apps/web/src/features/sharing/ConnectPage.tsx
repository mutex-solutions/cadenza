/**
 * `/connect?code=…`: another server asks to publish public copies to your
 * account here. It names the server and where it asked from, and shows the
 * code to check against the one on that server.
 */
import { useEffect, useState } from "react";
import type { PendingConnection } from "@cadenza/app-transport/api";
import { Button, ErrorText, useAction } from "@cadenza/ui-web";
import { useSearch } from "../../app/router.tsx";
import { useServices } from "../../app/services.tsx";
import "./sharing.css";

export default function ConnectPage() {
  const { client } = useServices();
  const code = new URLSearchParams(useSearch()).get("code") ?? "";
  const [pending, setPending] = useState<PendingConnection>();
  const [error, setError] = useState<unknown>(null);
  const [done, setDone] = useState<"connected" | "denied">();
  useEffect(() => {
    if (!code) return;
    client.call("connection-pending", { params: { code } }).then(setPending, (e: unknown) => setError(e));
  }, [client, code]);
  const approve = useAction(async () => {
    await client.call("connection-approve", { body: { code } });
    setDone("connected");
  });
  const deny = useAction(async () => {
    await client.call("connection-deny", { body: { code } });
    setDone("denied");
  });
  return (
    <main className="connect-page">
      <h1>Connect a server</h1>
      {!code && <p>This link has no code. Start again from the server you're connecting.</p>}
      <ErrorText error={error} />
      {done === "connected" && (
        <p role="status">Connected. {pending?.name} can now publish public copies to your account. You can close this tab.</p>
      )}
      {done === "denied" && <p role="status">Refused. Nothing was connected.</p>}
      {pending && !done && (
        <>
          <p>
            <b>{pending.name}</b> wants to publish public copies to your account here. It can't read your library or anything else.
          </p>
          <dl className="connect-facts">
            <dt>Code</dt>
            <dd className="mono">{code.toUpperCase()}</dd>
            <dt>Asked from</dt>
            <dd className="mono">{pending.from || "unknown address"}</dd>
          </dl>
          <p className="set-note">Only connect if you just pressed Connect on your own server and it shows this same code.</p>
          <div className="btn-row">
            <Button onClick={() => void deny.run()} busy={deny.busy}>
              Refuse
            </Button>
            <Button variant="pri" onClick={() => void approve.run()} busy={approve.busy}>
              Connect
            </Button>
          </div>
          <ErrorText error={approve.error ?? deny.error} />
        </>
      )}
    </main>
  );
}
