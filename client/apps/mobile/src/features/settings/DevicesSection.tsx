import { useCallback, useEffect, useState } from "react";
import { AppState, StyleSheet, View } from "react-native";
import { Text } from "../../ui/Text";
import { askVersion, byClientKind, DEVICE_POLL_MS, pendingDetail, pendingLine, spellCode, trustedLine } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { goneIsDone } from "@cadenza/app-transport";
import type { PendingDevice, TrustedDevice } from "@cadenza/app-transport/api";
import { Button } from "../../ui/Button";
import { ConfirmSheet } from "../../ui/ConfirmSheet";
import { Field } from "../../ui/Field";
import { Cell } from "../../ui/Cell";
import { CellGroup } from "../../ui/CellGroup";
import { LinkButton } from "../../ui/LinkButton";
import { Note } from "../../ui/Note";
import { SectionLabel } from "../../ui/SectionLabel";
import { useOpeningTap } from "../../ui/useOpeningTap";
import { errorText, useApp } from "../../context";
import { MONO, useTheme } from "../../theme";

/** Settings → Clients on a Local mode source: approved phones and browsers, grouped, and the ones asking to connect. */
export function DevicesSection() {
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
    void askVersion(client).then(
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
    act(async () => `${(await client.call("trusted-device-approve", { body: { code: c } })).name} is approved`);
  const deny = (p: PendingDevice) =>
    act(async () => {
      await client.call("trusted-device-deny", { body: { code: p.code } });
      return `Denied. ${p.name} can't connect`;
    });
  const remove = (d: TrustedDevice) => {
    setConfirming(null);
    void act(async () => {
      await goneIsDone(client.call("trusted-device-remove", { params: { id: d.id } }));
      return `${d.name} is signed out`;
    });
  };

  const row = (d: TrustedDevice) => {
    const isThisPhone = !!trustedDeviceId && d.id === trustedDeviceId;
    return (
      <Cell
        key={d.id}
        title={d.name}
        sub={
          <Text style={[styles.sub, { color: colors.muted }]}>
            {isThisPhone ? <Text style={{ color: colors.text2 }}>{S.settings.thisPhone} · </Text> : null}
            {trustedLine(d)}
          </Text>
        }
        right={
          <LinkButton
            label={S.sources.remove}
            accessibilityLabel={`${S.sources.remove} ${d.name}`}
            danger
            disabled={busy}
            onPress={() => setConfirming(d)}
            testID={`device-remove-${d.id}`}
          />
        }
      />
    );
  };

  // Two of the same model wait under one name: their codes tell the buttons apart for someone who can't see the card.
  const named = (p: PendingDevice) =>
    pending.some((o) => o.id !== p.id && o.name === p.name) ? `${p.name}, code ${spellCode(p.code)}` : p.name;

  // When one is answered, the next moves up under the finger.
  const opening = useOpeningTap(pending.map((p) => p.id).join());
  if (!local) return null;
  const groups = byClientKind(devices);
  return (
    <View>
      <SectionLabel sub>Phones</SectionLabel>
      <CellGroup testID="clients-phones">{groups.phone.length ? groups.phone.map(row) : <Cell title="No phone yet." />}</CellGroup>
      <SectionLabel sub>Browsers</SectionLabel>
      <CellGroup testID="clients-browsers">{groups.browser.length ? groups.browser.map(row) : <Cell title="No browser yet." />}</CellGroup>
      <Note>Local mode has no accounts. Each new phone or browser is approved once from a client you already trust.</Note>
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
      <View style={styles.code}>
        <Field label="Or type the code" value={code} onChangeText={setCode} autoCapitalize="characters" autoCorrect={false} />
        <Button
          title="Approve"
          kind="primary"
          disabled={busy || !code.trim()}
          onPress={() => void approve(code.trim())}
          testID="device-approve-code"
        />
      </View>
      {info ? <Note tone="done">{info}</Note> : null}
      {error ? <Note tone="error">{error}</Note> : null}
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
  p: { fontFamily: MONO, fontSize: 14, lineHeight: 20 },
  sub: { fontFamily: MONO, fontSize: 13, lineHeight: 18, marginTop: 1 },
  row: { flexDirection: "row", gap: 10 },
  request: { borderLeftWidth: 2.5, borderTopRightRadius: 14, borderBottomRightRadius: 14, padding: 14, gap: 12, marginTop: 12 },
  code: { marginTop: 16 },
});
