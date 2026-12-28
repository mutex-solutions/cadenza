import { useCallback, useEffect, useState } from "react";
import { AppState, StyleSheet, View } from "react-native";
import { DEVICE_POLL_MS, pendingDetail, pendingLine, spellCode } from "@cadenza/app-state";
import type { PendingDevice } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { useShell } from "../../app/shell";
import { errorText, useApp } from "../../context";
import { MONO, useTheme } from "../../theme";
import { Button } from "../../ui/Button";
import { Field } from "../../ui/Field";
import { Note } from "../../ui/Note";
import { SettingSheet } from "../../ui/SettingSheet";
import { Text } from "../../ui/Text";
import { useOpeningTap } from "../../ui/useOpeningTap";
import { knowFacts } from "./serverFacts";

interface Requests {
  pending: PendingDevice[];
  error: string;
  load: () => Promise<void>;
}

/** The phones and browsers asking to connect to a Local source, looked for while the page is open and the app in front. */
export function usePending(local: boolean): Requests {
  const { client } = useApp();
  const [pending, setPending] = useState<PendingDevice[]>([]);
  const [error, setError] = useState("");
  const load = useCallback(async () => {
    const { requests } = await client.call("trusted-device-requests");
    setPending(requests);
    setError("");
    knowFacts(client, { waiting: requests.length });
  }, [client]);
  useEffect(() => {
    if (!local) return;
    const tick = () => void load().catch((err: unknown) => setError(errorText(err)));
    let timer: ReturnType<typeof setInterval> | undefined;
    const poll = (state: typeof AppState.currentState) => {
      if (state === "inactive" || state === "background") {
        clearInterval(timer);
        timer = undefined;
      } else if (timer === undefined) {
        tick();
        timer = setInterval(tick, DEVICE_POLL_MS);
      }
    };
    poll(AppState.currentState);
    const sub = AppState.addEventListener("change", poll);
    return () => {
      sub.remove();
      clearInterval(timer);
    };
  }, [local, load]);
  return { pending, error, load };
}

/** Approve device on a Local source: the phones and browsers asking to connect, and a code to type. */
export function PendingDevices(props: { requests: Requests; visible: boolean; onClose: () => void; onChanged: () => void }) {
  const { colors } = useTheme();
  const { client } = useApp();
  const { toast } = useShell();
  const { visible, onChanged } = props;
  const { pending, load } = props.requests;
  const [code, setCode] = useState("");
  const [busy, setBusy] = useState(false);
  const [failed, setError] = useState("");
  const error = failed || props.requests.error;
  useEffect(() => setError(""), [visible]);

  async function act(run: () => Promise<string>) {
    setBusy(true);
    setError("");
    try {
      toast(await run());
      setCode("");
      onChanged();
      await load();
    } catch (err) {
      setError(errorText(err));
    } finally {
      setBusy(false);
    }
  }
  const approve = (c: string) =>
    act(async () => `${(await client.call("trusted-device-approve", { body: { code: c } })).name} is approved`);
  const deny = (p: PendingDevice) =>
    act(async () => {
      await client.call("trusted-device-deny", { body: { code: p.code } });
      return `Denied. ${p.name} can't connect`;
    });

  // Two of the same model wait under one name: their codes tell the buttons apart for someone who can't see the card.
  const named = (p: PendingDevice) =>
    pending.some((o) => o.id !== p.id && o.name === p.name) ? `${p.name}, code ${spellCode(p.code)}` : p.name;
  // When one is answered, the next moves up under the finger.
  const opening = useOpeningTap(pending.map((p) => p.id).join());
  return (
    <SettingSheet visible={visible} title={S.phoneSettings.approveDevice} onClose={props.onClose} testID="pending-devices">
      {pending.length > 0 ? <Note tone="strong">{S.settings.approveWarning}</Note> : null}
      {pending.map((p) => (
        <View key={p.id} {...opening} style={[styles.request, { backgroundColor: colors.accentSoft, borderLeftColor: colors.accent }]}>
          <Text accessibilityLabel={pendingLine({ ...p, code: spellCode(p.code) })} style={[styles.p, { color: colors.text }]}>
            {pendingLine(p)}
          </Text>
          <Text style={[styles.sub, { color: colors.mutedOnFill }]}>{pendingDetail(p)}</Text>
          <View style={styles.row}>
            <Button
              title="Deny"
              accessibilityLabel={`Deny ${named(p)}`}
              size="small"
              grow
              disabled={busy}
              onPress={() => void deny(p)}
              testID={`device-deny-${p.id}`}
            />
            <Button
              title="Approve"
              accessibilityLabel={`Approve ${named(p)}`}
              kind="primary"
              size="small"
              grow
              disabled={busy}
              onPress={() => void approve(p.code)}
              testID={`device-approve-${p.id}`}
            />
          </View>
        </View>
      ))}
      <Field
        label={pending.length ? "Or type the code" : "Code on the new device"}
        value={code}
        onChangeText={setCode}
        autoCapitalize="characters"
        autoCorrect={false}
      />
      <Button
        title="Approve"
        kind="primary"
        disabled={busy || !code.trim()}
        onPress={() => void approve(code.trim())}
        testID="device-approve-code"
      />
      {error ? <Note tone="error">{error}</Note> : null}
    </SettingSheet>
  );
}

const styles = StyleSheet.create({
  p: { fontFamily: MONO, fontSize: 14, lineHeight: 20 },
  sub: { fontFamily: MONO, fontSize: 13, lineHeight: 18, marginTop: 1 },
  row: { flexDirection: "row", gap: 10 },
  request: { borderLeftWidth: 2.5, borderTopRightRadius: 14, borderBottomRightRadius: 14, padding: 14, gap: 12 },
});
