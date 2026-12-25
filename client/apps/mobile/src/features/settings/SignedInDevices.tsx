import { useCallback, useState } from "react";
import { StyleSheet, View } from "react-native";
import { byClientKind, deviceSubtitle } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import type { SigninDevice } from "@cadenza/app-transport/api";
import { useApp } from "../../context";
import { MONO, useTheme } from "../../theme";
import { Cell } from "../../ui/Cell";
import { CellGroup } from "../../ui/CellGroup";
import { ConfirmSheet } from "../../ui/ConfirmSheet";
import { LinkButton } from "../../ui/LinkButton";
import { Note } from "../../ui/Note";
import { SectionLabel } from "../../ui/SectionLabel";
import { Text } from "../../ui/Text";
import { ApproveDeviceSheet } from "./ApproveDeviceSheet";
import { useSectionData } from "./useSectionData";

/**
 * Settings → Clients on a Public source: the phones and browsers signed in to your account, grouped, with sign-out,
 * and approving a new one by the code it shows.
 */
export function SignedInDevices() {
  const { colors } = useTheme();
  const { client } = useApp();
  const fetchDevices = useCallback(async () => (await client.call("signin-devices")).devices, [client]);
  const {
    data: devices,
    ownError,
    busy,
    error,
    setError,
    act,
  } = useSectionData<SigninDevice[]>("signin-devices", fetchDevices, "device.signed_in", "device.changed");
  const [confirm, setConfirm] = useState<SigninDevice | "others">();
  const [approving, setApproving] = useState(false);

  const ask = (what: SigninDevice | "others") => {
    setError("");
    setConfirm(what);
  };
  const one = confirm !== "others" ? confirm : undefined;

  if (!devices) return ownError ? <Note tone="error">{ownError}</Note> : null;
  const row = (d: SigninDevice) => (
    <Cell
      key={d.id}
      title={d.current ? S.settings.thisPhone : d.name || "A device"}
      sub={deviceSubtitle(d, Date.now(), devices)}
      right={
        d.current ? (
          <Text accessible style={[styles.mono, { color: colors.muted }]}>
            this one
          </Text>
        ) : (
          <LinkButton label="Sign out" danger disabled={busy} accessibilityLabel={`Sign out ${d.name}`} onPress={() => ask(d)} />
        )
      }
    />
  );
  // The app's password sign-in is recorded as a browser; the current sign-in here is always this phone.
  const groups = byClientKind(devices.map((d) => (d.current ? { ...d, kind: "app" } : d)));
  return (
    <View>
      <SectionLabel sub>Phones</SectionLabel>
      <CellGroup testID="clients-phones">{groups.phone.length ? groups.phone.map(row) : <Cell title="No phone yet." />}</CellGroup>
      <SectionLabel sub>Browsers</SectionLabel>
      <CellGroup testID="clients-browsers">{groups.browser.length ? groups.browser.map(row) : <Cell title="No browser yet." />}</CellGroup>
      <CellGroup style={styles.gap}>
        <Cell
          icon="plus"
          tone="add"
          title="Approve a phone or browser"
          sub="Sign in a new one with the code it shows."
          onPress={() => setApproving(true)}
          testID="approve-device"
        />
      </CellGroup>
      {/* A device approved by code can't sign the others out: the server refuses it. */}
      {devices.some((d) => !d.current) && !devices.find((d) => d.current)?.approved_by ? (
        <CellGroup style={styles.gap}>
          <Cell tone="danger" title="Sign out everywhere else" disabled={busy} onPress={() => ask("others")} />
        </CellGroup>
      ) : null}
      <ConfirmSheet
        visible={!!confirm}
        title={one ? `Sign out ${one.name || "this device"}?` : confirm ? "Sign out everywhere else?" : ""}
        message={one ? "It must sign in again to open your library." : "Only this phone will stay signed in."}
        danger
        confirmLabel="Sign out"
        cancelLabel="Cancel"
        busy={busy}
        error={error}
        onCancel={() => {
          if (!busy) {
            setConfirm(undefined);
            setError("");
          }
        }}
        onConfirm={() =>
          void act(
            async () => {
              if (one) await client.call("signin-device-end", { params: { id: one.id } });
              else await client.call("signin-devices-end-others");
              setConfirm(undefined);
            },
            one ? `${one.name || "The device"} is signed out` : "Signed out everywhere else",
          )
        }
      />
      {!confirm && error ? <Note tone="error">{error}</Note> : null}
      <ApproveDeviceSheet
        visible={approving}
        onClose={() => setApproving(false)}
        onDone={(message) => {
          setApproving(false);
          void act(async () => undefined, message);
        }}
      />
    </View>
  );
}

const styles = StyleSheet.create({
  mono: { fontFamily: MONO, fontSize: 12 },
  gap: { marginTop: 12 },
});
