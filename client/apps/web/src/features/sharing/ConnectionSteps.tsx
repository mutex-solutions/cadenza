/** A connection under way: the code to confirm on the source, then how it ended. */
import type { ConnectionStart } from "@cadenza/app-transport/api";
import { connectionActions } from "@cadenza/app-state";
import { Button, ErrorText } from "@cadenza/ui-web";

export function ConnectionSteps({
  conn,
  here = "this source",
  hosted,
  error,
  onCheck,
  onReset,
}: {
  conn: ConnectionStart;
  /** The source being connected, by its name. */
  here?: string;
  hosted?: boolean;
  error: unknown;
  onCheck?: () => void;
  onReset: () => void;
}) {
  const there = hosted ? "Cadenza Hosted" : "the source";
  return (
    <>
      {conn.status === "pending" && (
        <div className="set-connect-body">
          <p>
            Confirm code <b className="mono">{conn.code}</b> on {there}, signed in to the account you want to use. This lets {here}{" "}
            {connectionActions}.
          </p>
          <div className="btn-row">
            <a className="btn pri" href={conn.confirm_url} target="_blank" rel="noopener noreferrer">
              Open {there} to confirm
            </a>
            <Button onClick={onReset}>Cancel</Button>
          </div>
          <p className="set-hint">Waiting for you to confirm… The code works for 10 minutes.</p>
          <ErrorText error={error} onRetry={onCheck} retryLabel="Check again" />
        </div>
      )}
      {conn.status === "connected" && (
        <div className="set-connect-body">
          <p>
            Connected: {here} can now {connectionActions} on {there}.
          </p>
          <Button onClick={onReset}>Done</Button>
        </div>
      )}
      {(conn.status === "denied" || conn.status === "expired") && (
        <div className="set-connect-body">
          <p>
            {conn.status === "denied"
              ? `${hosted ? "Cadenza Hosted" : "The source"} refused the connection.`
              : "The code expired before it was confirmed."}
          </p>
          <Button onClick={onReset}>Try again</Button>
        </div>
      )}
      {conn.status !== "pending" && <ErrorText error={error} />}
    </>
  );
}
