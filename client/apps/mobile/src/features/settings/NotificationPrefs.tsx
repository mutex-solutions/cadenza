import { useEffect, useState } from "react";
import { View } from "react-native";
import { KIND_SWITCHES, quietLine, settingsToast, withQuietHours } from "@cadenza/app-state";
import type { NotificationSettings } from "@cadenza/app-transport/api";
import { useShell } from "../../app/shell";
import { errorText, useApp } from "../../context";
import { Cell } from "../../ui/Cell";
import { CellGroup } from "../../ui/CellGroup";
import { Note } from "../../ui/Note";
import { Switch } from "../../ui/Switch";
import { useLoadError } from "./settingsErrors";

/**
 * Settings → Notifications on one source (ADR-0016, the mock's Settings):
 * which kinds notify, Private titles and Quiet hours, as switches. The
 * server keeps them, so every device of the owner follows the same choices.
 */
export function NotificationPrefs() {
  const { client } = useApp();
  const { toast } = useShell();
  const [prefs, setPrefs] = useState<NotificationSettings | null>(null);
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
  }, [client]);

  async function save(next: NotificationSettings) {
    if (!prefs) return;
    setBusy(true);
    setError("");
    try {
      const saved = await client.call("notification-settings-set", { body: next });
      toast(settingsToast(prefs, saved));
      setPrefs(saved);
    } catch (e) {
      setError(errorText(e));
    } finally {
      setBusy(false);
    }
  }

  if (!prefs) return ownError ? <Note tone="error">{ownError}</Note> : null;
  const zone = Intl.DateTimeFormat().resolvedOptions().timeZone;
  // Each switch reads with its line under it ("Quiet hours, Off").
  const sw = (label: string, value: boolean, next: () => NotificationSettings, sub?: string) => (
    <Switch label={sub ? `${label}, ${sub}` : label} value={value} disabled={busy} onChange={() => void save(next())} />
  );
  return (
    <View>
      <CellGroup style={{ marginTop: 12 }}>
        {KIND_SWITCHES.map((k) => (
          <Cell
            key={k.key}
            title={k.label}
            sub={"note" in k ? k.note : undefined}
            right={sw(k.label, prefs[k.key], () => ({ ...prefs, [k.key]: !prefs[k.key] }), "note" in k ? k.note : undefined)}
          />
        ))}
      </CellGroup>
      <CellGroup style={{ marginTop: 12 }}>
        <Cell
          title="Private titles"
          sub="Lock screens show “An agent asks a question”, never what it wrote."
          right={sw(
            "Private titles",
            prefs.private_titles,
            () => ({ ...prefs, private_titles: !prefs.private_titles }),
            "Lock screens show “An agent asks a question”, never what it wrote.",
          )}
        />
        <Cell
          title="Quiet hours"
          sub={quietLine(prefs)}
          right={sw("Quiet hours", prefs.quiet.on, () => withQuietHours(prefs, !prefs.quiet.on, zone), quietLine(prefs))}
        />
      </CellGroup>
      <Note>Share requests from people you haven&apos;t accepted never notify.</Note>
      {error ? <Note tone="error">{error}</Note> : null}
    </View>
  );
}
