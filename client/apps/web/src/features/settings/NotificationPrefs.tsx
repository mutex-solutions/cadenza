/** Settings → Notifications: which kinds notify, what they show and quiet hours. */
import { useCallback, useEffect, useState } from "react";
import {
  changeNotificationSettings,
  KIND_SWITCHES,
  newestOnly,
  onSettingsSaved,
  quietLine,
  quietTimeError,
  settingsToast,
  timesLeft,
  type TypedTimes,
  withQuietHours,
} from "@cadenza/app-state";
import type { NotificationSettings } from "@cadenza/app-transport/api";
import { ErrorText, Switch, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import type { Say } from "./Notice.tsx";
import { NotificationShows } from "./NotificationShows.tsx";

/** The owner's choices, saved on the server so every device follows them. */
export function NotificationPrefs({ say }: { say: Say }) {
  const { client } = useServices();
  const [times, setTimes] = useState<TypedTimes | null>(null);
  const [prefs, setPrefs] = useState<NotificationSettings | null>(null);
  const [loadError, setLoadError] = useState<unknown>(null);
  const [ask] = useState(newestOnly);
  const load = useCallback(() => {
    const newest = ask();
    setLoadError(null);
    client.call("notification-settings").then(
      (data) => newest() && setPrefs(data),
      (e: unknown) => newest() && setLoadError(e),
    );
  }, [client, ask]);
  useEffect(() => {
    load();
    window.addEventListener("focus", load);
    // Settings sync brings another device's choices after the page has read its own.
    const off = onSettingsSaved(client, (_, bySync) => bySync && load());
    return () => {
      window.removeEventListener("focus", load);
      off();
    };
  }, [load, client]);

  const save = useAction(async (change: (now: NotificationSettings) => NotificationSettings) => {
    const { before, after } = await changeNotificationSettings(client, change);
    ask(); // An older read must not undo this save.
    say(settingsToast(before, after));
    setTimes(timesLeft(times, after));
    setPrefs(after);
  });

  if (!prefs) return <ErrorText error={loadError} onRetry={load} />;
  const { start, end } = { ...prefs.quiet, ...times };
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
      <NotificationShows prefs={prefs} busy={save.busy} say={say} onChange={(change) => void save.run(change)} />
      <ul className="set-cells set-after">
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
            From
            <input
              className="field"
              type="time"
              disabled={save.busy}
              value={start}
              onChange={(e) => setTimes({ ...times, start: e.target.value })}
            />
          </label>
          <label>
            Until
            <input
              className="field"
              type="time"
              disabled={save.busy}
              value={end}
              onChange={(e) => setTimes({ ...times, end: e.target.value })}
            />
          </label>
          <button
            type="button"
            className="set-link"
            disabled={save.busy || !!issue || !times}
            onClick={() => void save.run((now) => ({ ...now, quiet: { ...now.quiet, ...times } }))}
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
