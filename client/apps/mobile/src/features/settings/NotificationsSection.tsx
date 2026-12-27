import { useCallback, useEffect, useState, type ComponentProps } from "react";
import { AccessibilityInfo, StyleSheet, View, AppState } from "react-native";
import { Text } from "../../ui/Text";
import { timeAgo } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import type { Device, NotificationEntry } from "@cadenza/app-transport/api";
import { errorText, useApp } from "../../context";
import { NotAllowed } from "../../lib/notifyAsk";
import { missingPushSetup } from "../../lib/push";
import { deviceRows } from "../../lib/inbox";
import {
  disableNotifications,
  enableNotifications,
  ensureNotifications,
  openPhoneSettings,
  pushProblem,
  systemLimit,
  type SystemLimit,
} from "../../native/notifications";
import { MONO, useTheme } from "../../theme";
import { Cell } from "../../ui/Cell";
import { CellGroup } from "../../ui/CellGroup";
import { Note } from "../../ui/Note";
import { SectionLabel } from "../../ui/SectionLabel";
import { SwitchCell } from "../../ui/SwitchCell";
import { useLoadError } from "./settingsErrors";

const counted = (n: number, one: string, many: string) => `${n} ${n === 1 ? one : many}`;

/** Settings → Notifications for one source: this phone on or off, a test, and the delivery log. */
export function NotificationsSection(props: { title: string; titleRef?: ComponentProps<typeof SectionLabel>["ref"] }) {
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
  // Why this phone can't get notifications from this source; null when it can, and while checking.
  const [problem, setProblem] = useState<string | null>(null);
  // What the phone's own settings do to them; they may change while the app is away.
  const [limit, setLimit] = useState<SystemLimit | null>(null);
  // The person pressed the switch and Android or iOS, or they themselves, said no.
  const [refused, setRefused] = useState(false);
  // On here as far as the person is concerned, also while the server can't have this phone in its list.
  const [meant, setMeant] = useState(false);

  useEffect(() => {
    let live = true;
    void pushProblem(client).then((why) => live && setProblem(why));
    return () => {
      live = false;
    };
  }, [client]);

  const load = useCallback(async () => {
    // The server's list is the truth; the saved registration only says which device is this phone.
    let mine = (await ids.get())?.deviceId ?? null;
    setLimit(await systemLimit().catch(() => null));
    try {
      let list = (await client.call("devices")).devices;
      const listed = () => list.some((d) => d.id === mine);
      if (!listed()) {
        // Lost by the server, or its sign-in ended: the renewal registers it again, or forgets one removed elsewhere.
        await ensureNotifications(client, ids).catch(() => undefined); // the next start or foreground tries again
        const now = (await ids.get())?.deviceId ?? null;
        if (now && now !== mine) list = (await client.call("devices")).devices;
        mine = now;
        if (!listed()) mine = null;
      }
      setDevices(list);
      setLog((await client.call("notifications")).items);
      setLoadError("");
    } catch (err) {
      setLoadError(errorText(err));
    }
    setMeant((await ids.get()) !== null || (await ids.wanted()));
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
      const now = err instanceof NotAllowed ? await systemLimit().catch(() => null) : null;
      if (missingPushSetup(err)) setUnsupported(true);
      else if (now?.blocked) {
        // The switch says why, with the way to the phone's settings under it.
        setLimit(now);
        setRefused(true);
        AccessibilityInfo.announceForAccessibility(now.why);
      } else setError(errorText(err, S.notifications.failed));
    } finally {
      setBusy(false);
    }
  }

  const on = deviceId !== null && !limit?.blocked;
  // This phone failing to reach the relay stops no push to one already registered: the server sends them.
  const serverCantSend = problem !== null && problem !== S.notifications.relayUnreachable;
  // What the phone does concerns who has them on or just asked for them, and everybody once only its settings help.
  const held = limit && !limit.untouched && (meant || (limit.blocked && (refused || !limit.canAsk))) ? limit : null;
  const phoneSub =
    (serverCantSend && meant ? problem : held?.why) ??
    (deviceId === null || limit?.blocked ? S.notifications.off : "Gets a notification when an agent needs you.");
  return (
    <View>
      <SectionLabel ref={props.titleRef}>{props.title}</SectionLabel>
      <CellGroup>
        {unsupported ? (
          <Cell title="This phone" sub={S.notifications.noSetup} />
        ) : problem && !meant ? (
          <Cell testID="notify-problem" title="This phone" sub={problem} />
        ) : (
          <SwitchCell
            testID="notify-phone"
            title="This phone"
            label="Notifications on this phone"
            sub={phoneSub}
            value={on}
            disabled={busy}
            onChange={(next) =>
              void (next
                ? run(() => enableNotifications(client, ids), "Notifications are on.")
                : run(() => disableNotifications(client, ids), "Notifications are off."))
            }
          />
        )}
        {held ? (
          <Cell
            testID="notify-allow"
            title={S.notifications.openSettings}
            chevron
            onPress={() => void openPhoneSettings().catch(() => setError(S.notifications.cantOpenSettings))}
          />
        ) : null}
        {unsupported || serverCantSend || (problem && !meant) ? null : (
          <Cell
            testID="notify-test"
            icon="info"
            title="Send a test"
            sub="Goes to every device that has notifications on."
            disabled={busy}
            onPress={() =>
              void run(
                async () => void (await client.call("notification-test")),
                on
                  ? "Sent to at least one device. Check this phone for the alert."
                  : "Sent to your other devices. This phone has notifications off.",
              )
            }
          />
        )}
        <Cell
          icon="sort"
          title="Delivery log"
          sub={
            log.length ? `${counted(log.length, "entry", "entries")} · ${counted(devices.length, "device", "devices")}` : "Nothing sent yet"
          }
          chevron
          onPress={() => {
            // Pushes keep arriving while Settings stays open: read the log again each time it opens.
            if (!showLog) void load();
            setShowLog((s) => !s);
          }}
        />
      </CellGroup>
      {info ? <Note tone="done">{info}</Note> : null}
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
