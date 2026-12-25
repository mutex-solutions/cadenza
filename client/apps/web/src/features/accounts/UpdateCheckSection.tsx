import { useCallback, useEffect, useState } from "react";
import { momentText, timeAgo } from "@cadenza/app-state";
import type { UpdateCheck } from "@cadenza/app-transport/api";
import { Button, ErrorText, Switch, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";

const DOC = "https://github.com/mutex-solutions/cadenza/blob/main/docs/update-check.md";

/** Why there is no switch, per state the server's environment or build sets. */
const FIXED: Record<string, string> = {
  env_off: "Off, set by the server's environment (CADENZA_UPDATE_CHECK or DO_NOT_TRACK).",
  log: "The request goes to the server's log and is not sent (CADENZA_UPDATE_CHECK=log).",
  no_key: "This build never asks. Only the project's releases do.",
};

/** When the first request leaves; after it, "ok" and the other results of the last one, in words. */
function lastText(c: UpdateCheck): string {
  if (!c.last_at && c.first_at) {
    const when = c.first_at > Date.now() ? `on ${momentText(c.first_at)}` : "within minutes";
    return `Begins ${when}. Nothing has been sent yet.`;
  }
  if (!c.last_at) return "No request yet";
  const result = !c.last_result ? "no answer yet" : c.last_result === "ok" ? "answered" : `no version (${c.last_result})`;
  return `Last request: ${timeAgo(c.last_at)} · ${result}`;
}

/** Admin → Server: a newer version when one is out, the daily update check's switch, and exactly what it sends. */
export function UpdateCheckSection() {
  const { client } = useServices();
  const [check, setCheck] = useState<UpdateCheck | null>(null);
  const [error, setError] = useState<unknown>(null);
  const load = useCallback(() => {
    setError(null);
    client.call("update-check").then(setCheck, setError);
  }, [client]);
  useEffect(load, [load]);
  const toggle = useAction(async (on: boolean) => setCheck(await client.call("update-check-set", { body: { on } })));
  if (!check) return <ErrorText error={error} onRetry={load} />;
  const fixed = FIXED[check.state];
  const on = check.state === "on";
  const ask = check.state === "ask";
  return (
    <section className="set-section" aria-labelledby="update-check-title">
      <h2 id="update-check-title" className="set-lbl">
        Updates
      </h2>
      <div className="set-cells">
        {check.new_version && (
          <a className="set-cell" href={check.new_version_url} target="_blank" rel="noopener noreferrer">
            <span className="set-tx">
              <span className="set-ink">Version {check.new_version} is out</span>
              <small>What changed, and how to update. Nothing is installed by itself.</small>
            </span>
            <span className="set-chev set-out" aria-hidden="true">
              ↗
            </span>
          </a>
        )}
        <div className="set-cell">
          <span className="set-tx">
            {ask ? "May this server ask for the newest version once a day?" : "Ask for the newest version once a day"}
            <small>{ask ? "Nothing is sent until an admin says yes." : (fixed ?? lastText(check))}</small>
            <ErrorText error={toggle.error} />
          </span>
          {ask && (
            <span className="adm-answers">
              <Button small busy={toggle.busy} onClick={() => void toggle.run(false)}>
                No
              </Button>
              <Button small busy={toggle.busy} onClick={() => void toggle.run(true)}>
                Yes
              </Button>
            </span>
          )}
          {!fixed && !ask && (
            <Switch on={on} label="Ask for the newest version once a day" disabled={toggle.busy} onToggle={() => void toggle.run(!on)} />
          )}
        </div>
      </div>
      <p className="set-note">
        The Cadenza project counts servers by this request. It has a random id, the version, how the server was installed and its mode, no
        name or content. Cloudflare carries it and sees the address it comes from; the project does not store that address.{" "}
        <a href={DOC} target="_blank" rel="noopener noreferrer">
          What is sent and kept
        </a>
      </p>
      {check.request && (
        <details>
          <summary className="set-note">Show this server&apos;s request</summary>
          <pre className="mono adm-request">{check.request.join("\n")}</pre>
        </details>
      )}
    </section>
  );
}
