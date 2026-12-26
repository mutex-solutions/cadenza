import { updateCheckFixed, updateCheckNews, updateCheckText } from "@cadenza/app-state/web";
import { Button, ErrorText, Switch, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { useUpdateCheck } from "../../app/useUpdateCheck.ts";

const DOC = "https://github.com/mutex-solutions/cadenza/blob/main/docs/update-check.md";

/** Admin → Server: a newer version when one is out, the daily update check's switch, and exactly what it sends. */
export function UpdateCheckSection() {
  const { client } = useServices();
  const { check, error, load, show, settle } = useUpdateCheck(true);
  const toggle = useAction(async (on: boolean) => {
    try {
      show(await client.call("update-check-set", { body: { on } }));
    } catch (e) {
      settle(); // it may have been stored all the same
      throw e;
    }
  });
  if (!check) {
    if (!error && !toggle.error) return null; // the first read is on its way
    return (
      <section className="set-section" aria-labelledby="update-check-title">
        <h2 id="update-check-title" className="set-lbl">
          Updates
        </h2>
        <ErrorText error={error ?? toggle.error} onRetry={load} />
      </section>
    );
  }
  const news = updateCheckNews(check);
  const fixed = updateCheckFixed(check);
  const on = check.state === "on";
  const ask = check.state === "ask";
  return (
    <section className="set-section" aria-labelledby="update-check-title">
      <h2 id="update-check-title" className="set-lbl">
        Updates
      </h2>
      <div className="set-cells">
        {news && (
          <a className="set-cell" href={check.new_version_url} target="_blank" rel="noopener noreferrer">
            <span className="set-tx">
              <span className="set-ink">{news}</span>
              <small>What changed, and how to update. Nothing is installed by itself.</small>
            </span>
            <span className="set-chev set-out" aria-hidden="true">
              ↗
            </span>
          </a>
        )}
        <div className={`set-cell${ask ? " set-request" : ""}`}>
          <span className="set-tx">
            {ask ? "Check for new versions?" : "Ask for the newest version once a day"}
            <small>{updateCheckText(check)}</small>
            <ErrorText error={toggle.error} />
          </span>
          {ask && (
            <span className="set-actions">
              <Button small busy={toggle.busy} onClick={() => void toggle.run(false)}>
                No thanks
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
        name or content. Cloudflare carries it and sees the address it comes from; the project promises not to store that address.{" "}
        <a href={DOC} target="_blank" rel="noopener noreferrer">
          What is sent and kept
        </a>
      </p>
      {check.request && (
        <details>
          <summary className="set-note">Show an example with this server&apos;s id</summary>
          <pre className="mono adm-request">{check.request.join("\n")}</pre>
        </details>
      )}
    </section>
  );
}
