import { SpokenCode } from "../../app/SpokenCode.tsx";
/** A connection under way: the code to confirm on the source, then how it ended. */
import type { ConnectionStart } from "@cadenza/app-transport/api";
import { confirmPage, connectionLine } from "@cadenza/app-state";
import { Button, ErrorText } from "@cadenza/ui-web";

export function ConnectionSteps({
  conn,
  here = "this source",
  hosted,
  error,
  ended,
  onCheck,
  onReset,
}: {
  conn: ConnectionStart;
  /** The source being connected, by its name. */
  here?: string;
  hosted?: boolean;
  error: unknown;
  /** The last check says the connection can't finish: its code is no use any more. */
  ended?: boolean;
  onCheck?: () => void;
  onReset: () => void;
}) {
  const page = confirmPage(conn.confirm_url);
  const there = hosted ? "Cadenza Hosted" : "the source";
  return (
    <>
      {conn.status === "pending" && ended && (
        <div className="set-connect-body">
          <ErrorText error={error} onRetry={onReset} retryLabel="Start again" />
        </div>
      )}
      {conn.status === "pending" && !ended && (
        <div className="set-connect-body">
          <p>
            Confirm code <SpokenCode className="mono" code={conn.code} /> on {there}, signed in to the account you want to use. Once
            connected, {connectionLine(here)}
          </p>
          <div className="btn-row">
            {page && (
              <a className="btn pri" href={page} target="_blank" rel="noopener noreferrer">
                Open {there}
              </a>
            )}
            <Button onClick={onReset}>Cancel</Button>
          </div>
          <p className="set-hint">Waiting for you to confirm… The code works for 10 minutes.</p>
          <ErrorText error={error} onRetry={onCheck} retryLabel="Check again" />
        </div>
      )}
      {conn.status === "connected" && (
        <div className="set-connect-body">
          <p>
            Connected. {here} can now publish on {there}.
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
