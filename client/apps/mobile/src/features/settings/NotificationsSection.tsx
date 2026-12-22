import { useCallback, useEffect, useState } from "react";
import { StyleSheet, View, AppState } from "react-native";
import { Text } from "../../ui/Text";
import { timeAgo } from "@cadenza/app-state";
import type { Device, NotificationEntry } from "@cadenza/app-transport/api";
import { errorText, useApp } from "../../context";
import { missingPushSetup } from "../../lib/push";
import { deviceRows } from "../../lib/inbox";
import { S } from "@cadenza/strings";
import { disableNotifications, enableNotifications, pushAvailable } from "../../native/notifications";
import { MONO, useTheme } from "../../theme";
import { Cell } from "../../ui/Cell";
import { CellGroup } from "../../ui/CellGroup";
import { Note } from "../../ui/Note";
import { SectionLabel } from "../../ui/SectionLabel";
import { Switch } from "../../ui/Switch";
import { useLoadError } from "./settingsErrors";

/** Settings → Notifications for one source: this phone on or off, a test, and the delivery log. */
export function NotificationsSection(props: { title: string }) {
  const { colors } = useTheme();
  const { client, devices: ids } = useApp();
  const [deviceId, setDeviceId] = useState<string | null>(null);
  const [devices, setDevices] = useState<Device[]>([]);
  const [log, setLog] = useState<NotificationEntry[]>([]);
  const [showLog, setShowLog] = useState(false);
  const [unsupported, setUnsupported] = useState(false);
  const [busy, setBusy] = useState(false);
  const [loadError, setLoadError] = useState("");
  const [error, setError] = useState("");
  const [info, setInfo] = useState("");
  const ownError = useLoadError("notifications", loadError);
  // Null while checking; false while the push relay can't be reached (it isn't deployed yet).
  const [available, setAvailable] = useState<boolean | null>(null);

  useEffect(() => {
    let live = true;
    void pushAvailable(client).then((ok) => live && setAvailable(ok));
    return () => {
      live = false;
    };
  }, [client]);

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
      setLoadError("");
    } catch (err) {
      setLoadError(errorText(err));
    }
    setDeviceId(mine);
  }, [client, ids]);

  useEffect(() => {
    void load();
    const sub = AppState.addEventListener("change", (st) => st === "active" && void load());
    return () => sub.remove();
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
      if (missingPushSetup(err)) setUnsupported(true);
      else setError(errorText(err));
    } finally {
      setBusy(false);
    }
  }

  const on = deviceId !== null;
  return (
    <View>
      <SectionLabel>{props.title}</SectionLabel>
      <CellGroup>
        {unsupported ? (
          <Cell title="This phone" sub="Notifications are unavailable in this build." />
        ) : available === false && !on ? (
          <Cell testID="notify-soon" title="This phone" sub={S.notifications.comingSoon} />
        ) : (
          <Cell
            title="This phone"
            sub={on ? "Gets a notification when an agent needs you." : "Notifications are off on this phone."}
            right={
              <Switch
                testID="notify-phone"
                label="Notifications on this phone"
                value={on}
                disabled={busy}
                onChange={(next) =>
                  void (next
                    ? run(() => enableNotifications(client, ids), "Notifications are on.")
                    : run(() => disableNotifications(client, ids), "Notifications are off."))
                }
              />
            }
          />
        )}
        {unsupported || (available === false && !on) ? null : (
          <Cell
            testID="notify-test"
            icon="info"
            title="Send a test"
            sub="Checks the whole way to this phone."
            disabled={busy}
            onPress={() =>
              void run(async () => void (await client.call("notification-test")), "Test sent. It should arrive in a few seconds.")
            }
          />
        )}
        <Cell
          icon="sort"
          title="Delivery log"
          sub={log.length ? `${log.length} sent · ${devices.length} ${devices.length === 1 ? "device" : "devices"}` : "Nothing sent yet"}
          chevron
          onPress={() => {
            // Pushes keep arriving while Settings stays open: read the log again each time it opens.
            if (!showLog) void load();
            setShowLog((s) => !s);
          }}
        />
      </CellGroup>
      {info ? <Note>{info}</Note> : null}
      {error || ownError ? <Note tone="error">{error || ownError}</Note> : null}
      {showLog ? (
        <View style={styles.log}>
          {deviceRows(devices, deviceId).map((d) => (
            <Text key={d.id} style={[styles.small, { color: colors.text2 }]}>
              {d.name}
              {d.thisPhone ? " (this phone)" : ""} · {d.detail}
            </Text>
          ))}
          {log.slice(0, 10).map((n) => (
            <Text key={n.id} style={[styles.small, { color: n.status === "failed" ? colors.danger : colors.muted }]}>
              {n.title} · {n.provider ? `${n.provider} · ` : ""}
              {n.status === "failed" ? `failed: ${n.error ?? "unknown error"}` : n.status} · {timeAgo(n.created_at)}
            </Text>
          ))}
        </View>
      ) : null}
    </View>
  );
}

const styles = StyleSheet.create({
  log: { gap: 6, paddingHorizontal: 4, paddingTop: 10 },
  small: { fontFamily: MONO, fontSize: 12, lineHeight: 17 },
});
