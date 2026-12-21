/** A connection under way: the code to confirm on the source, then how it ended. */
import type { ConnectionStart } from "@cadenza/app-transport/api";
import { Button, ErrorText } from "@cadenza/ui-web";

export function ConnectionSteps({ conn, error, onReset }: { conn: ConnectionStart; error: unknown; onReset: () => void }) {
  return (
    <>
      {conn.status === "pending" && (
        <div className="set-connect-body">
          <p>
            Confirm code <b className="mono">{conn.code}</b> on the source, signed in to the account that should hold your public copies.
          </p>
          <div className="btn-row">
            <a className="btn pri" href={conn.confirm_url} target="_blank" rel="noopener noreferrer">
              Open the source to confirm
            </a>
            <Button onClick={onReset}>Cancel</Button>
          </div>
          <p className="set-hint">Waiting for you to confirm… The code works for 10 minutes.</p>
        </div>
      )}
      {conn.status === "connected" && (
        <div className="set-connect-body">
          <p>Connected. Public copies can now go there.</p>
          <Button onClick={onReset}>Done</Button>
        </div>
      )}
      {(conn.status === "denied" || conn.status === "expired") && (
        <div className="set-connect-body">
          <p>{conn.status === "denied" ? "The source refused the connection." : "The code expired before it was confirmed."}</p>
          <Button onClick={onReset}>Try again</Button>
        </div>
      )}
      <ErrorText error={error} />
    </>
  );
}
