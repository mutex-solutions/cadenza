import { useCallback, useEffect, useState } from "react";
import type { NotificationSettings as Settings } from "@cadenza/core";
import { useServices } from "../../app/services.tsx";
import { ErrorText } from "../../components/ErrorText.tsx";
import { useAction } from "../../lib/useAsync.ts";

type Kind = "question" | "review" | "request" | "publish";

/** The kinds you can turn off, in the mock's words (design/app-web.html, Settings → Notifications). */
const KINDS: { kind: Kind; label: string; note?: string }[] = [
  { kind: "question", label: "When an agent asks a question" },
  { kind: "review", label: "When an agent wants your OK" },
  {
    kind: "request",
    label: "When an agent wants to read or publish something of yours",
    note: "The notification opens the request. It never approves it.",
  },
  { kind: "publish", label: "When an agent publishes something" },
];

/** The browser's time zone, so quiet hours follow the owner's clock. */
function timeZone(): string {
  try {
    return Intl.DateTimeFormat().resolvedOptions().timeZone || "UTC";
  } catch {
    return "UTC";
  }
}

function Toggle(props: { label: string; note?: string | undefined; on: boolean; busy: boolean; onChange: (on: boolean) => void }) {
  return (
    <label className="row" style={{ padding: "6px 0" }}>
      <span style={{ flex: 1 }}>
        {props.label}
        {props.note && (
          <span className="small muted" style={{ display: "block" }}>
            {props.note}
          </span>
        )}
      </span>
      <input type="checkbox" role="switch" checked={props.on} disabled={props.busy} onChange={(e) => props.onChange(e.target.checked)} />
    </label>
  );
}

/** Settings → Notifications: which kinds notify, private titles and quiet hours (ADR-0016). */
export function NotificationSettings() {
  const { client } = useServices();
  const [settings, setSettings] = useState<Settings | null>(null);
  const [loadError, setLoadError] = useState<unknown>(null);
  useEffect(() => {
    client.call("notification-settings").then(setSettings, setLoadError);
  }, [client]);

  const save = useAction(
    useCallback(
      async (next: Settings) => {
        setSettings(next);
        try {
          setSettings(await client.call("notification-settings-set", { body: { ...next, quiet: { ...next.quiet, tz: timeZone() } } }));
        } catch (e) {
          setSettings(settings); // put the switch back
          throw e;
        }
      },
      [client, settings],
    ),
  );

  if (loadError) return <ErrorText error={loadError} />;
  if (!settings) return <p className="muted small">Loading…</p>;
  const quiet = settings.quiet;
  const setQuiet = (q: Partial<Settings["quiet"]>) => void save.run({ ...settings, quiet: { ...quiet, ...q } });
  return (
    <div aria-label="What notifies you" role="group">
      {KINDS.map(({ kind, label, note }) => (
        <Toggle
          key={kind}
          label={label}
          note={note}
          on={settings[kind]}
          busy={save.busy}
          onChange={(on) => void save.run({ ...settings, [kind]: on })}
        />
      ))}
      <Toggle
        label="Private titles"
        note="Lock screens show “An agent asks a question”, never what it wrote."
        on={settings.private_titles}
        busy={save.busy}
        onChange={(on) => void save.run({ ...settings, private_titles: on })}
      />
      <Toggle
        label="Quiet hours"
        note={quiet.on ? `${quiet.start} to ${quiet.end}. You get one summary when they end.` : "Off"}
        on={quiet.on}
        busy={save.busy}
        onChange={(on) => setQuiet({ on })}
      />
      {quiet.on && (
        <div className="row small">
          <label>
            From <input type="time" value={quiet.start} onChange={(e) => e.target.value && setQuiet({ start: e.target.value })} />
          </label>
          <label>
            to <input type="time" value={quiet.end} onChange={(e) => e.target.value && setQuiet({ end: e.target.value })} />
          </label>
        </div>
      )}
      <p className="small muted">Share requests from people you haven't accepted never notify.</p>
      <ErrorText error={save.error} />
    </div>
  );
}
