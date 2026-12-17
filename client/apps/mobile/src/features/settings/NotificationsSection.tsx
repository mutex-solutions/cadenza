import { useCallback, useEffect, useState } from "react";
import { StyleSheet, Text, View } from "react-native";
import { timeAgo } from "@cadenza/app-state";
import type { Device, NotificationEntry } from "@cadenza/app-transport/api";
import { Button } from "../../ui/Button";
import { Message } from "../../ui/Message";
import { errorText, useApp } from "../../context";
import { deviceRows } from "../../lib/inbox";
import { disableNotifications, enableNotifications } from "../../native/notifications";
import { MONO, useTheme } from "../../theme";

/** Settings → Notifications for one source: on or off on this phone, a test, the devices and what was sent. */
export function NotificationsSection(props: { title: string }) {
  const { colors } = useTheme();
  const { client, devices: ids } = useApp();
  const [deviceId, setDeviceId] = useState<string | null>(null);
  const [devices, setDevices] = useState<Device[]>([]);
  const [log, setLog] = useState<NotificationEntry[]>([]);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [info, setInfo] = useState("");

  const load = useCallback(async () => {
    // The server's list is the truth; the saved registration only says which device is this phone.
    let mine = (await ids.get())?.deviceId ?? null;
    try {
      const list = (await client.call("devices")).devices;
      setDevices(list);
      if (mine && !list.some((d) => d.id === mine)) {
        await ids.clear();
        mine = null;
      }
      setLog((await client.call("notifications")).items);
    } catch (err) {
      setError(errorText(err));
    }
    setDeviceId(mine);
  }, [client, ids]);

  useEffect(() => {
    void load();
  }, [load]);

  async function run(f: () => Promise<void>, done: string) {
    setBusy(true);
    setError("");
    setInfo("");
    try {
      await f();
      setInfo(done);
      await load();
    } catch (err) {
      setError(errorText(err));
    } finally {
      setBusy(false);
    }
  }

  return (
    <View style={styles.wrap}>
      <Text accessibilityRole="header" style={[styles.h, { color: colors.text }]}>
        {props.title}
      </Text>
      <Text style={[styles.p, { color: colors.muted }]}>
        {deviceId
          ? "This phone gets a notification when an agent needs you. Titles stay private on the lock screen."
          : "Notifications are off on this phone."}
      </Text>
      <View style={styles.row}>
        {deviceId ? (
          <Button title="Turn off" onPress={() => run(() => disableNotifications(client, ids), "Notifications are off.")} busy={busy} />
        ) : (
          <Button
            title="Turn on"
            kind="primary"
            onPress={() => run(() => enableNotifications(client, ids), "Notifications are on.")}
            busy={busy}
          />
        )}
        <Button
          title="Send a test"
          onPress={() => run(async () => void (await client.call("notification-test")), "Test sent. It should arrive in a few seconds.")}
          disabled={busy}
        />
      </View>
      {info ? <Message>{info}</Message> : null}
      {error ? <Message kind="error">{error}</Message> : null}
      {deviceRows(devices, deviceId).map((d) => (
        <Text key={d.id} style={[styles.p, { color: colors.text2 }]}>
          {d.name}
          {d.thisPhone ? " (this phone)" : ""} · {d.detail}
        </Text>
      ))}
      {log.slice(0, 10).map((n) => (
        <Text key={n.id} style={[styles.small, { color: n.status === "failed" ? colors.danger : colors.muted }]}>
          {n.title} · {n.provider} · {n.status === "failed" ? `failed: ${n.error ?? "unknown error"}` : n.status} · {timeAgo(n.created_at)}
        </Text>
      ))}
    </View>
  );
}

const styles = StyleSheet.create({
  wrap: { gap: 8 },
  h: { fontFamily: MONO, fontSize: 16, fontWeight: "700", marginTop: 12 },
  p: { fontFamily: MONO, fontSize: 13 },
  small: { fontFamily: MONO, fontSize: 12 },
  row: { flexDirection: "row", gap: 8, flexWrap: "wrap" },
});
