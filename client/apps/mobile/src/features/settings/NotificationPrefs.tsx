import { useEffect, useState } from "react";
import { View } from "react-native";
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
import { useShell } from "../../app/shell";
import { errorText, useApp } from "../../context";
import { Field } from "../../ui/Field";
import { Button } from "../../ui/Button";
import { Cell } from "../../ui/Cell";
import { CellGroup } from "../../ui/CellGroup";
import { Note } from "../../ui/Note";
import { Switch } from "../../ui/Switch";
import { useLoadError } from "./settingsErrors";

type Change = (now: NotificationSettings) => NotificationSettings;

/** Settings → Notifications on one source. The server keeps them, so every device of the owner follows them. */
export function NotificationPrefs() {
  const { client } = useApp();
  const { toast } = useShell();
  const [times, setTimes] = useState<Pick<NotificationSettings["quiet"], "start" | "end"> | null>(null);
  const [prefs, setPrefs] = useState<NotificationSettings | null>(null);
  const [push, setPush] = useState<PushConfig | null>();
  const [busy, setBusy] = useState(false);
  const [loadError, setLoadError] = useState("");
  const [error, setError] = useState("");
  const ownError = useLoadError("notification-settings", loadError);

  useEffect(() => {
    client.call("notification-settings").then(
      (p) => {
        setPrefs(p);
        setLoadError("");
      },
      (e: unknown) => setLoadError(errorText(e)),
    );
    // A server that can't say gets the words for the usual route.
    client.call("push-config").then(setPush, () => setPush(null));
  }, [client]);

  async function save(change: Change) {
    setBusy(true);
    setError("");
    try {
      const { before, after } = await changeNotificationSettings(client, change);
      toast(settingsToast(before, after));
      if (!after.quiet.on || (times?.start === after.quiet.start && times.end === after.quiet.end)) setTimes(null);
      setPrefs(after);
    } catch (e) {
      setError(errorText(e));
    } finally {
      setBusy(false);
    }
  }

  if (!prefs) return ownError ? <Note tone="error">{ownError}</Note> : null;
  const { start, end } = times ?? prefs.quiet;
  const issue = quietTimeError(start, end);
  const zone = Intl.DateTimeFormat().resolvedOptions().timeZone;
  // Each switch reads with its line under it ("Quiet hours, Off").
  const sw = (label: string, value: boolean, change: Change, sub?: string, wait = false) => (
    <Switch label={sub ? `${label}, ${sub}` : label} value={value} disabled={busy || wait} onChange={() => void save(change)} />
  );
  return (
    <View>
      <CellGroup style={{ marginTop: 12 }}>
        {KIND_SWITCHES.map((k) => (
          <Cell
            key={k.key}
            title={k.label}
            sub={"note" in k ? k.note : undefined}
            right={sw(k.label, prefs[k.key], (now) => ({ ...now, [k.key]: !prefs[k.key] }), "note" in k ? k.note : undefined)}
          />
        ))}
      </CellGroup>
      <CellGroup style={{ marginTop: 12 }}>
        <Cell
          title="Private titles"
          sub={privateTitlesLine(prefs, push)}
          right={sw(
            "Private titles",
            prefs.private_titles,
            (now) => ({ ...now, private_titles: !prefs.private_titles }),
            privateTitlesLine(prefs, push),
            privateTitlesWait(prefs, push),
          )}
        />
        <Cell
          title="Quiet hours"
          sub={quietLine(prefs)}
          right={sw("Quiet hours", prefs.quiet.on, (now) => withQuietHours(now, !prefs.quiet.on, zone), quietLine(prefs))}
        />
      </CellGroup>
      {prefs.quiet.on && (
        <View style={{ marginTop: 12 }}>
          <Field
            label="Start time"
            value={start}
            maxLength={5}
            editable={!busy}
            onChangeText={(value) => setTimes({ start: value, end })}
          />
          <Field label="End time" value={end} maxLength={5} editable={!busy} onChangeText={(value) => setTimes({ start, end: value })} />
          {issue ? <Note tone="error">{issue}</Note> : null}
          <Button
            title="Save times"
            disabled={busy || !!issue || !times}
            onPress={() => void save((now) => ({ ...now, quiet: { ...now.quiet, start, end } }))}
          />
        </View>
      )}
      <Note>Share requests from people you haven&apos;t accepted never notify.</Note>
      {error ? <Note tone="error">{error}</Note> : null}
    </View>
  );
}
