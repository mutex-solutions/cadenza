import { useEffect, useState } from "react";
import { StyleSheet, View } from "react-native";
import * as Clipboard from "expo-clipboard";
import { CLI_INSTALL, codeComplete, loginCommands, normalizeCode } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { useShell } from "../../app/shell";
import { errorText, useApp } from "../../context";
import { MONO, useTheme } from "../../theme";
import { Button } from "../../ui/Button";
import { Field } from "../../ui/Field";
import { Note } from "../../ui/Note";
import { SettingSheet } from "../../ui/SettingSheet";
import { Text } from "../../ui/Text";
import { placesOf } from "../../lib/newPlace";
import { SourcePicker } from "../sources/SourcePicker";
import { useChosenSource } from "../sources/useChosenSource";

/** Pair a CLI: the install line and `cadenza login` with this source's address, then the code it shows. */
export function PairSheet(props: { visible: boolean; onClose: () => void; onPaired?: () => void; chooseSource?: boolean }) {
  const { colors } = useTheme();
  const app = useApp();
  const { toast, sources } = useShell();
  const targets = props.chooseSource ? placesOf(sources) : [];
  const { to, asks, choose } = useChosenSource(targets, props.visible ? "open" : null, props.chooseSource ? app.sourceId : undefined);
  const client = props.chooseSource ? to && sources.conns[to]?.client : app.client;
  const url = props.chooseSource ? (targets.find((s) => s.id === to)?.url ?? "") : app.serverUrl;
  const login = loginCommands(url)[0]?.command ?? "cadenza login <address>";
  const copy = (text: string) => void Clipboard.setStringAsync(text).then(() => toast("Copied"));
  const [code, setCode] = useState("");
  const [name, setName] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  useEffect(() => {
    if (!props.visible) return;
    setCode("");
    setName("");
    setError("");
  }, [props.visible]);

  async function approve() {
    if (!client) return;
    setBusy(true);
    setError("");
    try {
      const out = await client.call("pair-approve", { body: { code: normalizeCode(code), name: name.trim() } });
      props.onClose();
      toast(`${out.name} is paired`);
      props.onPaired?.();
    } catch (e) {
      setError(errorText(e));
    } finally {
      setBusy(false);
    }
  }

  return (
    <SettingSheet
      visible={props.visible}
      title="Pair a CLI"
      close={S.phoneSettings.cancel}
      onClose={props.onClose}
      testID="pair-sheet"
      act={
        <>
          {error ? <Note tone="error">{error}</Note> : null}
          <Button
            title="Approve"
            kind="primary"
            disabled={!client || !codeComplete(code)}
            busy={busy}
            onPress={() => void approve()}
            testID="pair-approve"
          />
        </>
      }
    >
      <Text style={[styles.hint, { color: colors.text2 }]}>On the computer where your agents work, install the CLI if needed:</Text>
      <View style={styles.line}>
        <Text style={[styles.mono, styles.cmd, { color: colors.text }]} selectable>
          {CLI_INSTALL.unix}
        </Text>
        <Button
          title="Copy"
          accessibilityLabel="Copy the install command"
          onPress={() => copy(CLI_INSTALL.unix)}
          testID="pair-copy-install"
        />
      </View>
      <Text style={[styles.hint, { color: colors.text2 }]}>Then run this and enter the code it shows:</Text>
      <View style={styles.line}>
        <Text style={[styles.mono, styles.cmd, { color: colors.text }]} selectable testID="pair-login">
          {login}
        </Text>
        <Button title="Copy" accessibilityLabel="Copy the login command" onPress={() => copy(login)} testID="pair-copy-login" />
      </View>
      <SourcePicker label="Pair with" sources={targets} value={to} onChange={choose} evenOne={asks} />
      {props.chooseSource && !to ? <Note>Choose a server.</Note> : null}
      <Field
        label="Code"
        value={code}
        onChangeText={setCode}
        autoCapitalize="characters"
        autoCorrect={false}
        placeholder="KQ7-4XM"
        testID="pair-code"
      />
      <Field
        label="Computer name (optional)"
        value={name}
        onChangeText={setName}
        autoCapitalize="none"
        autoCorrect={false}
        placeholder="laptop"
      />
    </SettingSheet>
  );
}

const styles = StyleSheet.create({
  hint: { fontFamily: MONO, fontSize: 14, lineHeight: 20 },
  mono: { fontFamily: MONO, fontWeight: "600" },
  line: { flexDirection: "row", alignItems: "center", gap: 8 },
  cmd: { flex: 1, fontSize: 13 },
});
