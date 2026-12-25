/** A source you could connect to make public links: pressing it runs the code flow right here. */
import { useId, useState } from "react";
import type { ShareRow } from "@cadenza/app-state";
import { ErrorText } from "@cadenza/ui-web";
import { ConnectAddressForm } from "./ConnectAddressForm.tsx";
import { ConnectionSteps } from "./ConnectionSteps.tsx";
import { DestHead } from "./DestHead.tsx";
import { HOSTED_WEB_URL, useConnection } from "./useConnection.ts";

export function ConnectRow({
  row,
  onConnected,
  pollMs = 2000,
}: {
  row: Extract<ShareRow, { kind: "connect" }>;
  onConnected: () => void;
  pollMs?: number;
}) {
  const { conn, hosted, start, pollError, ended, checkAgain, reset } = useConnection(onConnected, pollMs);
  const [typing, setTyping] = useState(false);
  const about = useId();
  const head = (
    <DestHead icon="plus" lead={row.lead} title={row.title} address={row.address} lineId={about}>
      {row.line}
    </DestHead>
  );
  const startOver = () => {
    reset();
    setTyping(false);
  };
  if (conn) {
    return (
      <li className="cz-dest" aria-live="polite">
        {head}
        <ConnectionSteps conn={conn} hosted={hosted} error={pollError} ended={ended} onCheck={checkAgain} onReset={startOver} />
      </li>
    );
  }
  if (typing) {
    return (
      <li className="cz-dest">
        {head}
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
    <li className="cz-dest">
      <button
        type="button"
        className="share-open"
        aria-label={row.lead ? `${row.lead}: ${row.title}` : row.title}
        aria-describedby={about}
        disabled={start.busy}
        onClick={() => (row.hosted ? void start.run(HOSTED_WEB_URL) : setTyping(true))}
      >
        {head}
      </button>
      <ErrorText error={start.error} />
    </li>
  );
}
