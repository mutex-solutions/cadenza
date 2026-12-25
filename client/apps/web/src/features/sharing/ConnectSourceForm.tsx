/**
 * Settings → Sharing: connect this source to a Public source by code. That source's owner confirms the same code
 * there, and this one then publishes copies to that account.
 */
import { useEffect, useState } from "react";
import { isHostedAddress } from "@cadenza/app-state";
import { ErrorText, Icon } from "@cadenza/ui-web";
import { ConnectAddressForm } from "./ConnectAddressForm.tsx";
import { ConnectionSteps } from "./ConnectionSteps.tsx";
import { HOSTED_WEB_URL, useConnection } from "./useConnection.ts";
import "./sharing.css";

export function ConnectSourceForm({
  onConnected,
  here = "this source",
  hosted = true,
  origin = location.origin,
  pollMs = 2000,
}: {
  onConnected: () => void;
  /** The source being connected, by its name. */
  here?: string;
  hosted?: boolean;
  /** This server's address: Cadenza Hosted never offers to connect to itself. */
  origin?: string;
  pollMs?: number;
}) {
  const offerHosted = hosted && !isHostedAddress(origin);
  const { conn, hosted: toHosted, start, pollError, ended, checkAgain, reset } = useConnection(onConnected, pollMs);
  const [typing, setTyping] = useState(false);
  // The Welcome's "Connect Cadenza Hosted" lands here with ?connect=hosted: start at once, so it is one action.
  const { run } = start;
  useEffect(() => {
    const q = new URLSearchParams(location.search);
    if (!offerHosted || q.get("connect") !== "hosted") return;
    q.delete("connect");
    history.replaceState(null, "", location.pathname + (q.size ? `?${q}` : ""));
    void run(HOSTED_WEB_URL);
  }, [offerHosted, run]);
  const startOver = () => {
    reset();
    setTyping(false);
  };

  if (conn) {
    return (
      <li className="set-cell set-connect" aria-live="polite">
        <ConnectionSteps
          conn={conn}
          here={here}
          hosted={toHosted}
          error={pollError}
          ended={ended}
          onCheck={checkAgain}
          onReset={startOver}
        />
      </li>
    );
  }
  if (typing) {
    return (
      <li>
        <ConnectAddressForm
          onStart={(url) => void start.run(url)}
          busy={start.busy}
          error={start.error}
          onCancel={() => setTyping(false)}
        />
      </li>
    );
  }
  return (
    <>
      {offerHosted && (
        <li>
          <button type="button" className="set-cell set-add" disabled={start.busy} onClick={() => void start.run(HOSTED_WEB_URL)}>
            <Icon name="plus" size={18} />
            <span className="set-tx">
              Connect Cadenza Hosted
              <span className="set-sub">Publish public links from {here} through cadenza.mutex.solutions</span>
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
      {start.error ? (
        <li>
          <ErrorText error={start.error} />
        </li>
      ) : null}
    </>
  );
}
