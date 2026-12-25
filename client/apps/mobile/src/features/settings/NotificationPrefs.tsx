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
  timesLeft,
  type TypedTimes,
  withQuietHours,
} from "@cadenza/app-state";
import type { NotificationSettings, PushConfig } from "@cadenza/app-transport/api";
import { useShell } from "../../app/shell";
import { errorText, useApp } from "../../context";
import { Field } from "../../ui/Field";
import { Button } from "../../ui/Button";
import { CellGroup } from "../../ui/CellGroup";
import { Note } from "../../ui/Note";
import { SwitchCell } from "../../ui/SwitchCell";
import { useLoadError } from "./settingsErrors";

type Change = (now: NotificationSettings) => NotificationSettings;

/** Settings → Notifications on one source. The server keeps them, so every device of the owner follows them. */
export function NotificationPrefs() {
  const { client } = useApp();
  const { toast } = useShell();
  const [times, setTimes] = useState<TypedTimes | null>(null);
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
      setTimes(timesLeft(times, after));
      setPrefs(after);
    } catch (e) {
      setError(errorText(e));
    } finally {
      setBusy(false);
    }
  }

  if (!prefs) return ownError ? <Note tone="error">{ownError}</Note> : null;
  const { start, end } = { ...prefs.quiet, ...times };
  const issue = quietTimeError(start, end);
  const zone = Intl.DateTimeFormat().resolvedOptions().timeZone;
  return (
    <View>
      <CellGroup style={{ marginTop: 12 }}>
        {KIND_SWITCHES.map((k) => (
          <SwitchCell
            key={k.key}
            title={k.label}
            sub={"note" in k ? k.note : undefined}
            value={prefs[k.key]}
            disabled={busy}
            onChange={(on) => void save((now) => ({ ...now, [k.key]: on }))}
          />
        ))}
      </CellGroup>
      <CellGroup style={{ marginTop: 12 }}>
        <SwitchCell
          title="Private titles"
          sub={privateTitlesLine(prefs, push)}
          value={prefs.private_titles}
          disabled={busy || privateTitlesWait(prefs, push)}
          onChange={(on) => void save((now) => ({ ...now, private_titles: on }))}
        />
        <SwitchCell
          title="Quiet hours"
          sub={quietLine(prefs)}
          value={prefs.quiet.on}
          disabled={busy}
          onChange={(on) => void save((now) => withQuietHours(now, on, zone))}
        />
      </CellGroup>
      {prefs.quiet.on && (
        <View style={{ marginTop: 12 }}>
          <Field
            label="Start time"
            value={start}
            maxLength={5}
            editable={!busy}
            onChangeText={(value) => setTimes({ ...times, start: value })}
          />
          <Field label="End time" value={end} maxLength={5} editable={!busy} onChangeText={(value) => setTimes({ ...times, end: value })} />
          {issue ? <Note tone="error">{issue}</Note> : null}
          <Button
            title="Save times"
            disabled={busy || !!issue || !times}
            onPress={() => void save((now) => ({ ...now, quiet: { ...now.quiet, ...times } }))}
          />
        </View>
      )}
      <Note>Share requests from people you haven&apos;t accepted never notify.</Note>
      {error ? <Note tone="error">{error}</Note> : null}
    </View>
  );
}
