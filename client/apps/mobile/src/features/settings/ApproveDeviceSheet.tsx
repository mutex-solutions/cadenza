import { useEffect, useState } from "react";
import { StyleSheet, View } from "react-native";
import { approveFacts, spellCode } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import type { PendingDevice } from "@cadenza/app-transport/api";
import { errorText, useApp } from "../../context";
import { Button } from "../../ui/Button";
import { Field } from "../../ui/Field";
import { Note } from "../../ui/Note";
import { SettingSheet } from "../../ui/SettingSheet";

/** Approve a phone or browser into your own account: type the code it shows, check what the server saw ask, then approve or deny. */
export function ApproveDeviceSheet(props: { visible: boolean; onClose: () => void; onDone: (message: string) => void }) {
  const { client } = useApp();
  const [code, setCode] = useState("");
  const [found, setFound] = useState<PendingDevice | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  useEffect(() => {
    if (props.visible) return;
    setCode("");
    setFound(null);
    setError("");
  }, [props.visible]);

  async function run(f: () => Promise<void>) {
    setBusy(true);
    setError("");
    try {
      await f();
    } catch (e) {
      setError(errorText(e));
    } finally {
      setBusy(false);
    }
  }
  const look = () => run(async () => setFound(await client.call("trusted-device-lookup", { body: { code: code.trim() } })));
  const approve = (p: PendingDevice) =>
    run(async () => {
      await client.call("trusted-device-approve", { body: { code: p.code } });
      props.onDone(`${p.name} is signed in to your account`);
    });
  const deny = (p: PendingDevice) =>
    run(async () => {
      await client.call("trusted-device-deny", { body: { code: p.code } });
      props.onDone(`Denied. ${p.name} can't sign in`);
    });

  return (
    <SettingSheet
      visible={props.visible}
      title={found ? "Approve this device?" : "Approve device"}
      close={S.phoneSettings.cancel}
      onClose={props.onClose}
      step={found?.id}
      testID="approve-device-sheet"
      act={
        found ? (
          <View style={styles.row}>
            <Button title="Deny" grow disabled={busy} onPress={() => void deny(found)} testID="approve-device-deny" />
            <Button title="Approve" kind="primary" grow disabled={busy} onPress={() => void approve(found)} testID="approve-device-ok" />
          </View>
        ) : (
          <Button
            title="Continue"
            kind="primary"
            busy={busy}
            disabled={!code.trim()}
            onPress={() => void look()}
            testID="approve-device-look"
          />
        )
      }
    >
      {found ? (
        <>
          <Note>{approveFacts(found)}</Note>
          <Note accessibilityLabel={`${S.settings.callsItself(found.name)} It shows code ${spellCode(found.code)}`}>
            {S.settings.callsItself(found.name)} It shows code {found.code}
          </Note>
          <Note tone="strong">{S.settings.approveWarning}</Note>
          {error ? <Note tone="error">{error}</Note> : null}
        </>
      ) : (
        <>
          <Note>{S.settings.approveHow}</Note>
          <Field
            label="Code on the new device"
            value={code}
            onChangeText={setCode}
            placeholder="KQ7M-4XRT"
            autoCapitalize="characters"
            autoCorrect={false}
            testID="approve-device-code"
          />
          {error ? <Note tone="error">{error}</Note> : null}
        </>
      )}
    </SettingSheet>
  );
}

const styles = StyleSheet.create({
  row: { flexDirection: "row", gap: 10 },
});
