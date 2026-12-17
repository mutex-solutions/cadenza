import { useCallback, useEffect, useState } from "react";
import { StyleSheet, Text, View } from "react-native";
import { DEVICE_POLL_MS, pendingLine, trustedLine } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import type { PendingDevice, TrustedDevice } from "@cadenza/app-transport/api";
import { Button } from "../../ui/Button";
import { ConfirmSheet } from "../../ui/ConfirmSheet";
import { Field } from "../../ui/Field";
import { Message } from "../../ui/Message";
import { errorText, useApp } from "../../context";
import { MONO, useTheme } from "../../theme";

/**
 * Settings → Devices on a Local mode source (R67): the phones and browsers
 * approved so far, and the ones asking to connect, approved or denied by
 * the code they show. Other modes sign in instead, so it shows nothing.
 */
export function DevicesSection(props: { title: string }) {
  const { colors } = useTheme();
  const { client, trustedDeviceId } = useApp();
  const [local, setLocal] = useState(false);
  const [devices, setDevices] = useState<TrustedDevice[]>([]);
  const [pending, setPending] = useState<PendingDevice[]>([]);
  const [confirming, setConfirming] = useState<TrustedDevice | null>(null);
  const [code, setCode] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [info, setInfo] = useState("");

  const load = useCallback(async () => {
    const [d, p] = await Promise.all([client.call("trusted-devices"), client.call("trusted-device-requests")]);
    setDevices(d.devices);
    setPending(p.requests);
  }, [client]);

  useEffect(() => {
    let live = true;
    void client.call("version").then(
      (v) => live && setLocal(v.mode === "local"),
      () => undefined,
    );
    return () => {
      live = false;
    };
  }, [client]);

  useEffect(() => {
    if (!local) return;
    const tick = () => void load().catch((err: unknown) => setError(errorText(err)));
    tick();
    const t = setInterval(tick, DEVICE_POLL_MS);
    return () => clearInterval(t);
  }, [local, load]);

  async function act(run: () => Promise<string>) {
    setBusy(true);
    setError("");
    try {
      setInfo(await run());
      setCode("");
      await load();
    } catch (err) {
      setError(errorText(err));
    } finally {
      setBusy(false);
    }
  }
  const approve = (c: string) =>
    act(async () => `${(await client.call("trusted-device-approve", { body: { code: c } })).name} is connected`);
  const deny = (p: PendingDevice) =>
    act(async () => {
      await client.call("trusted-device-deny", { body: { code: p.code } });
      return `Denied. ${p.name} can't connect`;
    });
  const remove = (d: TrustedDevice) => {
    setConfirming(null);
    void act(async () => {
      await client.call("trusted-device-remove", { params: { id: d.id } });
      return `${d.name} is signed out`;
    });
  };

  if (!local) return null;
  return (
    <View style={styles.wrap}>
      <Text accessibilityRole="header" style={[styles.h, { color: colors.text }]}>
        {props.title}
      </Text>
      <Text style={[styles.p, { color: colors.muted }]}>
        Local mode has no accounts. Each new device is approved once from one you already trust.
      </Text>
      {devices.map((d) => {
        const isThisPhone = !!trustedDeviceId && d.id === trustedDeviceId;
        return (
          <View key={d.id} style={styles.row}>
            <View style={styles.grow}>
              <View style={styles.nameRow}>
                <Text style={[styles.name, { color: colors.text }]}>{d.name}</Text>
                {isThisPhone ? <Text style={[styles.p, { color: colors.muted }]}>{S.settings.thisPhone}</Text> : null}
              </View>
              <Text style={[styles.p, { color: colors.muted }]}>{trustedLine(d)}</Text>
            </View>
            <Button
              title={`${S.sources.remove} ${d.name}`}
              kind="danger"
              disabled={busy}
              onPress={() => setConfirming(d)}
              testID={`device-remove-${d.id}`}
            />
          </View>
        );
      })}
      {pending.map((p) => (
        <View key={p.id} style={[styles.request, { borderColor: colors.line }]}>
          <Text style={[styles.p, { color: colors.text }]}>{pendingLine(p)}</Text>
          <View style={styles.row}>
            <Button title="Deny" disabled={busy} onPress={() => void deny(p)} testID={`device-deny-${p.id}`} />
            <Button title="Approve" kind="primary" disabled={busy} onPress={() => void approve(p.code)} testID={`device-approve-${p.id}`} />
          </View>
        </View>
      ))}
      <Field label="Or type the code" value={code} onChangeText={setCode} autoCapitalize="characters" autoCorrect={false} />
      <Button
        title="Approve"
        kind="primary"
        disabled={busy || !code.trim()}
        onPress={() => void approve(code.trim())}
        testID="device-approve-code"
      />
      {info ? <Message>{info}</Message> : null}
      {error ? <Message kind="error">{error}</Message> : null}
      <ConfirmSheet
        visible={confirming !== null}
        title={confirming ? S.settings.removeDeviceQuestion(confirming.name) : ""}
        message={S.settings.removeDeviceNote}
        confirmLabel={S.sources.remove}
        cancelLabel={S.sources.keepIt}
        danger
        busy={busy}
        onConfirm={() => {
          if (confirming) remove(confirming);
        }}
        onCancel={() => setConfirming(null)}
      />
    </View>
  );
}

const styles = StyleSheet.create({
  wrap: { gap: 8, marginTop: 12 },
  h: { fontFamily: MONO, fontSize: 16, fontWeight: "700" },
  p: { fontFamily: MONO, fontSize: 13 },
  name: { fontFamily: MONO, fontSize: 14, fontWeight: "700" },
  nameRow: { flexDirection: "row", alignItems: "baseline", gap: 8, flexWrap: "wrap" },
  row: { flexDirection: "row", alignItems: "center", gap: 8 },
  grow: { flex: 1 },
  request: { borderWidth: 1, borderRadius: 4, padding: 10, gap: 8 },
});
