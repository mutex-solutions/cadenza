import { useCallback, useEffect, useState } from "react";
import { timeAgo } from "@cadenza/app-state";
import type { AdminAction } from "@cadenza/app-transport/api";
import { ErrorText } from "@cadenza/ui-web";
import { linkReference } from "./InviteReceipt.tsx";
import { SecurityEntries } from "../signin/index.ts";
import { useServices } from "../../app/services.tsx";

/** "role" → "Changed a role": what each admin action reads as. */
const ACTIONS: Record<string, string> = {
  role: "Changed a role",
  suspend: "Suspended an account",
  unsuspend: "Unsuspended an account",
  delete: "Deleted an account",
  "delete-self": "Deleted their own account",
  quota: "Changed limits",
  "invite-link": "Created an invite link",
  "invite-link-end": "Ended an invite link",
  invite: "Invited someone",
  "invite-revoke": "Revoked an invite",
  "handle-remove": "Removed a @name",
  mode: "Changed the server mode",
  "update-check": "Changed the daily update check",
  "report-open": "Opened a report",
  "report-dismissed": "Dismissed a report",
  "report-removed": "Took down a reported page",
  "report-suspended": "Suspended a reported account",
};

/** An action name in words: the table's, else "account_role" as "Account role". */
function actionText(action: string): string {
  const known = ACTIONS[action];
  if (known) return known;
  const words = action.replace(/[._-]+/g, " ").trim();
  return words.charAt(0).toUpperCase() + words.slice(1);
}

function actionDetails({ actor, action, target, detail }: AdminAction) {
  if (target && (action === "invite-link" || action === "invite-link-end")) return `${actor} → Link ${linkReference(target)}`;
  return actor + (target ? ` → ${target}` : "") + (detail ? ` · ${detail}` : "");
}

/** Admin → Security log: what admins did on this server, newest first. */
export function SecurityLogSection() {
  const { client } = useServices();
  const [items, setItems] = useState<AdminAction[] | null>(null);
  const [error, setError] = useState<unknown>(null);
  const load = useCallback(() => {
    setError(null);
    client.call("admin-log").then(
      (r) => setItems(r.items),
      (e: unknown) => {
        setItems(null);
        setError(e);
      },
    );
  }, [client]);
  useEffect(load, [load]);
  return (
    <>
      <section className="set-section" aria-labelledby="log-title">
        <h2 id="log-title" className="set-lbl">
          Server-wide events
        </h2>
        {error ? <ErrorText error={error} onRetry={load} /> : null}
        {!error && items === null && <p className="set-hint">Loading…</p>}
        {items && (
          <ul className="set-cells" aria-label="Admin actions">
            {items.map((it, n) => (
              <li key={`${it.at}-${n}`} className="set-cell">
                <span className="set-tx">
                  <span className="set-wrap">{actionText(it.action)}</span>
                  <small>{actionDetails(it)}</small>
                </span>
                <time className="adm-log-when" dateTime={new Date(it.at).toISOString()}>
                  {timeAgo(it.at)}
                </time>
              </li>
            ))}
            {items.length === 0 && (
              <li className="set-cell">
                <span className="set-tx">
                  <small>Nothing yet.</small>
                </span>
              </li>
            )}
          </ul>
        )}
      </section>
      <section className="set-section" aria-labelledby="your-log-title">
        <h2 id="your-log-title" className="set-lbl">
          Your sign-ins and security events
        </h2>
        <SecurityEntries />
      </section>
    </>
  );
}
