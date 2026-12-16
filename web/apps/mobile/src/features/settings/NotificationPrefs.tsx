import { useEffect, useState } from "react";
import { StyleSheet, Text, View } from "react-native";
import { KIND_SWITCHES, quietLine, settingsToast, withQuietHours } from "@cadenza/app-state";
import type { NotificationSettings } from "@cadenza/app-transport/api";
import { useShell } from "../../app/shell";
import { errorText, useApp } from "../../context";
import { MONO, useTheme } from "../../theme";
import { Message } from "../../ui/Message";
import { SheetItem } from "../../ui/SheetItem";

/**
 * Settings → Notifications on one source (ADR-0016, the mock's Settings):
 * which kinds notify, Private titles and Quiet hours. The server keeps them,
 * so every device of the owner follows the same choices.
 */
export function NotificationPrefs() {
  const { colors } = useTheme();
  const { client } = useApp();
  const { toast } = useShell();
  const [prefs, setPrefs] = useState<NotificationSettings | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  useEffect(() => {
    client.call("notification-settings").then(setPrefs, (e: unknown) => setError(errorText(e)));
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

  if (!prefs) return error ? <Message kind="error">{error}</Message> : null;
  const zone = Intl.DateTimeFormat().resolvedOptions().timeZone;
  return (
    <View>
      {KIND_SWITCHES.map((k) => (
        <SheetItem
          key={k.key}
          kind="switch"
          label={k.label}
          hint={"note" in k ? k.note : undefined}
          checked={prefs[k.key]}
          disabled={busy}
          onPress={() => void save({ ...prefs, [k.key]: !prefs[k.key] })}
        />
      ))}
      <SheetItem
        kind="switch"
        label="Private titles"
        hint="Lock screens show “An agent asks a question”, never what it wrote."
        checked={prefs.private_titles}
        disabled={busy}
        onPress={() => void save({ ...prefs, private_titles: !prefs.private_titles })}
      />
      <SheetItem
        kind="switch"
        label="Quiet hours"
        hint={quietLine(prefs)}
        checked={prefs.quiet.on}
        disabled={busy}
        onPress={() => void save(withQuietHours(prefs, !prefs.quiet.on, zone))}
      />
      <Text style={[styles.note, { color: colors.muted }]}>Share requests from people you haven&apos;t accepted never notify.</Text>
      {error ? <Message kind="error">{error}</Message> : null}
    </View>
  );
}

const styles = StyleSheet.create({
  note: { fontFamily: MONO, fontSize: 12, paddingHorizontal: 8, paddingTop: 4 },
});
