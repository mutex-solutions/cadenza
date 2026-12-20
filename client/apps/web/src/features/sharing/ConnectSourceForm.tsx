/**
 * Connect this server to a Public source by code (round 1: no pasted keys):
 * Cadenza Hosted in one press, or any Public source by its address. The
 * source shows the same code to its signed-in owner, who confirms it there;
 * this server then publishes copies to that account.
 */
import { useEffect, useState, type FormEvent } from "react";
import type { ConnectionStart } from "@cadenza/app-transport/api";
import { Button, ErrorText, Icon, TextField, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import "./sharing.css";

/** Cadenza Hosted's web address. */
const HOSTED_WEB_URL = "https://cadenza.mutex.solutions";

export function ConnectSourceForm({
  onConnected,
  hosted = true,
  pollMs = 2000,
}: {
  onConnected: () => void;
  hosted?: boolean;
  pollMs?: number;
}) {
  const { client } = useServices();
  const [typing, setTyping] = useState(false);
  const [url, setUrl] = useState("");
  const [conn, setConn] = useState<ConnectionStart>();
  const start = useAction(async (to: string) => {
    setConn(await client.call("connection-start", { body: { url: to } }));
  });
  const [pollError, setPollError] = useState<unknown>(null);
  useEffect(() => {
    if (conn?.status !== "pending") return;
    const t = setTimeout(() => {
      client.call("connection-status", { params: { id: conn.id } }).then(
        (next) => {
          setConn(next);
          if (next.status === "connected") onConnected();
        },
        (e: unknown) => setPollError(e),
      );
    }, pollMs);
    return () => clearTimeout(t);
  }, [client, conn, pollMs, onConnected]);
  const reset = () => {
    setConn(undefined);
    setTyping(false);
    setUrl("");
    setPollError(null);
  };
  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (url.trim()) void start.run(url.trim());
  };

  if (conn) {
    return (
      <li className="set-cell set-connect" aria-live="polite">
        {conn.status === "pending" && (
          <div className="set-connect-body">
            <p>
              Confirm code <b className="mono">{conn.code}</b> on the source, signed in to the account that should hold your public copies.
            </p>
            <div className="btn-row">
              <a className="btn pri" href={conn.confirm_url} target="_blank" rel="noopener noreferrer">
                Open the source to confirm
              </a>
              <Button onClick={reset}>Cancel</Button>
            </div>
            <p className="set-hint">Waiting for you to confirm… The code works for 10 minutes.</p>
          </div>
        )}
        {conn.status === "connected" && (
          <div className="set-connect-body">
            <p>Connected. Public copies can now go there.</p>
            <Button onClick={reset}>Done</Button>
          </div>
        )}
        {(conn.status === "denied" || conn.status === "expired") && (
          <div className="set-connect-body">
            <p>{conn.status === "denied" ? "The source refused the connection." : "The code expired before it was confirmed."}</p>
            <Button onClick={reset}>Try again</Button>
          </div>
        )}
        <ErrorText error={pollError} />
      </li>
    );
  }
  if (typing) {
    return (
      <li>
        <form className="set-form" onSubmit={submit} aria-label="Connect a source" noValidate>
          <TextField
            label="Address of the source"
            type="url"
            placeholder="https://cadenza.example.com"
            hint="The address you open it at in a browser. It must be a Public server."
            value={url}
            onChange={(e) => setUrl(e.target.value)}
            // eslint-disable-next-line jsx-a11y/no-autofocus -- opened on purpose: typing starts here
            autoFocus
          />
          <ErrorText error={start.error} />
          <div className="btn-row">
            <Button onClick={() => setTyping(false)}>Cancel</Button>
            <Button variant="pri" type="submit" busy={start.busy} disabled={!url.trim()}>
              Get a code
            </Button>
          </div>
        </form>
      </li>
    );
  }
  return (
    <>
      {hosted && (
        <li>
          <button type="button" className="set-cell set-add" disabled={start.busy} onClick={() => void start.run(HOSTED_WEB_URL)}>
            <Icon name="plus" size={18} />
            <span className="set-tx">
              Connect Cadenza Hosted
              <span className="set-sub mono">cadenza.mutex.solutions</span>
            </span>
          </button>
        </li>
      )}
      <li>
        <button type="button" className="set-cell set-add" onClick={() => setTyping(true)}>
          <Icon name="plus" size={18} />
          Connect another source
        </button>
      </li>
      {!typing && start.error ? (
        <li>
          <ErrorText error={start.error} />
        </li>
      ) : null}
    </>
  );
}
