import { useCallback, useEffect, useState } from "react";
import { StyleSheet, View } from "react-native";
import { Text } from "../../ui/Text";
import { deviceSubtitle, securityEntryDetail, securityEntryText, timeAgo } from "@cadenza/app-state";
import type { PasskeyView, SecurityEntry, SigninDevice } from "@cadenza/app-transport/api";
import { useShell } from "../../app/shell";
import { errorText, useApp } from "../../context";
import { MONO, useTheme } from "../../theme";
import { Cell } from "../../ui/Cell";
import { CellGroup } from "../../ui/CellGroup";
import { LinkButton } from "../../ui/LinkButton";
import { Note } from "../../ui/Note";
import { SectionLabel } from "../../ui/SectionLabel";
import { Sheet } from "../../ui/Sheet";
import { ApproveDeviceSheet } from "./ApproveDeviceSheet";
import { useLoadError } from "./settingsErrors";

/** Settings → Sign-in: your passkeys, signed-in devices (and approving a new one by its code) and security log. Server-wide methods are in the web admin. */
export function SignInSection(props: { title: string }) {
  const { colors } = useTheme();
  const { client } = useApp();
  const { toast } = useShell();
  const [keys, setKeys] = useState<PasskeyView[]>([]);
  const [devices, setDevices] = useState<SigninDevice[] | null>(null);
  const [log, setLog] = useState<SecurityEntry[] | null>(null);
  const [approving, setApproving] = useState(false);
  const [busy, setBusy] = useState(false);
  const [loadError, setLoadError] = useState("");
  const [error, setError] = useState("");
  const ownError = useLoadError("signin", loadError);

  const load = useCallback(async () => {
    try {
      const [k, d] = await Promise.all([client.call("passkeys"), client.call("signin-devices")]);
      setKeys(k.passkeys);
      setDevices(d.devices);
      setLoadError("");
    } catch (e) {
      setLoadError(errorText(e));
    }
  }, [client]);
  useEffect(() => {
    void load();
  }, [load]);

  async function act(f: () => Promise<unknown>, done: string) {
    setBusy(true);
    setError("");
    try {
      await f();
      toast(done);
      await load();
    } catch (e) {
      setError(errorText(e));
    } finally {
      setBusy(false);
    }
  }
  const openLog = () =>
    void client.call("security-log").then(
      (r) => setLog(r.entries),
      (e: unknown) => setError(errorText(e)),
    );

  if (!devices) return ownError ? <Note tone="error">{ownError}</Note> : null;
  const others = devices.filter((d) => !d.current);
  return (
    <View>
      <SectionLabel>{props.title}</SectionLabel>
      <CellGroup testID="passkeys">
        {keys.length ? (
          keys.map((k) => (
            <Cell
              key={k.id}
              icon="key"
              title={k.name || "Passkey"}
              sub={`${k.synced ? "Synced" : "This device only"} · added ${timeAgo(k.created_at)} ago`}
              right={
                <LinkButton
                  label="Remove"
                  danger
                  disabled={busy}
                  accessibilityLabel={`Remove passkey ${k.name}`}
                  onPress={() => void act(() => client.call("passkey-remove", { params: { id: k.id } }), "Passkey removed")}
                />
              }
            />
          ))
        ) : (
          <Cell icon="key" title="Passkeys" sub="None yet. The safest way in: add one from the web app on this phone." />
        )}
      </CellGroup>
      <SectionLabel>Signed-in devices</SectionLabel>
      <CellGroup testID="signin-devices">
        {devices.map((d) => (
          <Cell
            key={d.id}
            title={d.name || "A device"}
            sub={deviceSubtitle(d)}
            right={
              d.current ? (
                <Text style={[styles.mono, { color: colors.muted }]}>this one</Text>
              ) : (
                <LinkButton
                  label="Sign out"
                  danger
                  disabled={busy}
                  accessibilityLabel={`Sign out ${d.name}`}
                  onPress={() => void act(() => client.call("signin-device-end", { params: { id: d.id } }), `${d.name} is signed out`)}
                />
              )
            }
          />
        ))}
        {others.length && !devices.find((d) => d.current)?.approved_by ? (
          <Cell
            tone="danger"
            title="Sign out everywhere else"
            disabled={busy}
            onPress={() => void act(() => client.call("signin-devices-end-others"), "Signed out everywhere else")}
          />
        ) : null}
        <Cell
          icon="plus"
          tone="add"
          title="Approve a phone or browser"
          sub="Sign in a new one with the code it shows."
          onPress={() => setApproving(true)}
          testID="approve-device"
        />
      </CellGroup>
      <CellGroup style={{ marginTop: 12 }}>
        <Cell title="Security log" sub="Sign-ins, failures and setting changes." chevron onPress={openLog} testID="security-log" />
      </CellGroup>
      {error ? <Note tone="error">{error}</Note> : null}
      <Sheet visible={log !== null} title="Security log" onClose={() => setLog(null)} testID="security-log-sheet">
        <CellGroup>
          {(log ?? []).slice(0, 50).map((e) => (
            <Cell
              key={e.id}
              title={securityEntryText(e)}
              sub={securityEntryDetail(e) || undefined}
              right={<Text style={[styles.mono, { color: colors.muted }]}>{timeAgo(e.at)}</Text>}
            />
          ))}
          {log && !log.length ? <Cell title="Nothing yet" /> : null}
        </CellGroup>
      </Sheet>
      <ApproveDeviceSheet
        visible={approving}
        onClose={() => setApproving(false)}
        onDone={(message) => {
          setApproving(false);
          toast(message);
          void load();
        }}
      />
    </View>
  );
}

const styles = StyleSheet.create({
  mono: { fontFamily: MONO, fontSize: 12 },
});
