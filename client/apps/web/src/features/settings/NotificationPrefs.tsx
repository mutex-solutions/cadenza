/** Settings → Notifications: which kinds notify, private titles and quiet hours. */
import { useCallback, useEffect, useState } from "react";
import {
  changeNotificationSettings,
  KIND_SWITCHES,
  privateTitlesLine,
  privateTitlesWait,
  quietLine,
  quietTimeError,
  settingsToast,
  withQuietHours,
} from "@cadenza/app-state";
import type { NotificationSettings, PushConfig } from "@cadenza/app-transport/api";
import { ErrorText, Switch, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import type { Say } from "./Notice.tsx";

/** The owner's choices, saved on the server so every device follows them. */
export function NotificationPrefs({ say }: { say: Say }) {
  const { client } = useServices();
  const [times, setTimes] = useState<Pick<NotificationSettings["quiet"], "start" | "end"> | null>(null);
  const [prefs, setPrefs] = useState<NotificationSettings | null>(null);
  const [push, setPush] = useState<PushConfig | null>();
  const [loadError, setLoadError] = useState<unknown>(null);
  const load = useCallback(() => {
    setLoadError(null);
    client.call("notification-settings").then(setPrefs, setLoadError);
    // A server that can't say gets the words for the usual route.
    client.call("push-config").then(setPush, () => setPush(null));
  }, [client]);
  useEffect(load, [load]);

  const save = useAction(async (change: (now: NotificationSettings) => NotificationSettings) => {
    const { before, after } = await changeNotificationSettings(client, change);
    say(settingsToast(before, after));
    if (!after.quiet.on || (times?.start === after.quiet.start && times.end === after.quiet.end)) setTimes(null);
    setPrefs(after);
  });

  if (!prefs) return <ErrorText error={loadError} onRetry={load} />;
  const { start, end } = times ?? prefs.quiet;
  const issue = quietTimeError(start, end);
  const zone = Intl.DateTimeFormat().resolvedOptions().timeZone;
  return (
    <>
      <ul className="set-cells">
        {KIND_SWITCHES.map((k) => (
          <li key={k.key} className="set-cell">
            <span className="set-tx">
              {k.label}
              {"note" in k && <small>{k.note}</small>}
            </span>
            <Switch
              on={prefs[k.key]}
              label={k.label}
              disabled={save.busy}
              onToggle={() => void save.run((now) => ({ ...now, [k.key]: !prefs[k.key] }))}
            />
          </li>
        ))}
      </ul>
      <ul className="set-cells">
        <li className="set-cell">
          <span className="set-tx">
            Private titles
            <small>{privateTitlesLine(prefs, push)}</small>
          </span>
          <Switch
            on={prefs.private_titles}
            label="Private titles"
            disabled={save.busy || privateTitlesWait(prefs, push)}
            onToggle={() => void save.run((now) => ({ ...now, private_titles: !prefs.private_titles }))}
          />
        </li>
        <li className="set-cell">
          <span className="set-tx">
            Quiet hours
            <small>{quietLine(prefs)}</small>
          </span>
          <Switch
            on={prefs.quiet.on}
            label="Quiet hours"
            disabled={save.busy}
            onToggle={() => void save.run((now) => withQuietHours(now, !prefs.quiet.on, zone))}
          />
        </li>
      </ul>
      {prefs.quiet.on && (
        <div className="set-quiet">
          <label>
            Start time
            <input
              className="field"
              type="time"
              disabled={save.busy}
              value={start}
              onChange={(e) => setTimes({ start: e.target.value, end })}
            />
          </label>
          <label>
            End time
            <input
              className="field"
              type="time"
              disabled={save.busy}
              value={end}
              onChange={(e) => setTimes({ start, end: e.target.value })}
            />
          </label>
          <button
            type="button"
            className="set-link"
            disabled={save.busy || !!issue || !times}
            onClick={() => void save.run((now) => ({ ...now, quiet: { ...now.quiet, start, end } }))}
          >
            Save times
          </button>
          {issue && <small role="alert">{issue}</small>}
        </div>
      )}
      <p className="set-note">Share requests from people you haven't accepted never notify.</p>
      <ErrorText error={save.error} />
    </>
  );
}
