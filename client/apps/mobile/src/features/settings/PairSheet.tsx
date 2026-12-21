import { useEffect, useState } from "react";
import { StyleSheet, View } from "react-native";
import * as Clipboard from "expo-clipboard";
import { CLI_INSTALL, codeComplete, loginCommands, normalizeCode, sourceHint } from "@cadenza/app-state";
import { useShell } from "../../app/shell";
import { errorText, useApp } from "../../context";
import { MONO, useTheme } from "../../theme";
import { Button } from "../../ui/Button";
import { CellGroup } from "../../ui/CellGroup";
import { SectionLabel } from "../../ui/SectionLabel";
import { SheetItem } from "../../ui/SheetItem";
import { Field } from "../../ui/Field";
import { Note } from "../../ui/Note";
import { Sheet } from "../../ui/Sheet";
import { Text } from "../../ui/Text";

/** Pair a CLI: the install line and `cadenza login` with this source's address, then the code it shows. */
export function PairSheet(props: { visible: boolean; onClose: () => void; onPaired?: () => void; chooseSource?: boolean }) {
  const { colors } = useTheme();
  const app = useApp();
  const { toast, sources } = useShell();
  const targets = props.chooseSource ? (sources.list ?? []).filter((s) => sources.conns[s.id]?.signedIn) : [];
  const [to, setTo] = useState(app.sourceId);
  const client = (targets.length > 1 && sources.conns[to]?.client) || app.client;
  const url = (targets.length > 1 && targets.find((s) => s.id === to)?.url) || app.serverUrl;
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
    setTo(app.sourceId);
  }, [props.visible, app.sourceId]);

  async function approve() {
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
    <Sheet visible={props.visible} title="Pair a CLI" onClose={props.onClose} testID="pair-sheet">
      <Text style={[styles.hint, { color: colors.text2 }]}>On the computer where your agents work, install the CLI if needed:</Text>
      <View style={styles.line}>
        <Text style={[styles.mono, styles.cmd, { color: colors.text }]} selectable>
          {CLI_INSTALL.unix}
        </Text>
        <Button title="Copy" onPress={() => copy(CLI_INSTALL.unix)} testID="pair-copy-install" />
      </View>
      <Text style={[styles.hint, { color: colors.text2 }]}>Then run this and enter the code it shows:</Text>
      <View style={styles.line}>
        <Text style={[styles.mono, styles.cmd, { color: colors.text }]} selectable testID="pair-login">
          {login}
        </Text>
        <Button title="Copy" onPress={() => copy(login)} testID="pair-copy-login" />
      </View>
      {targets.length > 1 ? (
        <>
          <SectionLabel inSheet>Pair with</SectionLabel>
          <CellGroup>
            {targets.map((s) => (
              <SheetItem
                key={s.id}
                kind="radio"
                label={s.name}
                hint={sourceHint(targets, s)}
                checked={to === s.id}
                onPress={() => setTo(s.id)}
              />
            ))}
          </CellGroup>
        </>
      ) : null}
      <Field
        label="Code"
        value={code}
        onChangeText={setCode}
        autoCapitalize="characters"
        autoCorrect={false}
        placeholder="KQ7-4XM"
        testID="pair-code"
      />
      <Field label="Name (optional)" value={name} onChangeText={setName} autoCapitalize="none" autoCorrect={false} placeholder="vm0" />
      {error ? <Note tone="error">{error}</Note> : null}
      <Button
        title="Approve"
        kind="primary"
        disabled={!codeComplete(code)}
        busy={busy}
        onPress={() => void approve()}
        testID="pair-approve"
      />
    </Sheet>
  );
}

const styles = StyleSheet.create({
  hint: { fontFamily: MONO, fontSize: 14, lineHeight: 20 },
  mono: { fontFamily: MONO, fontWeight: "600" },
  line: { flexDirection: "row", alignItems: "center", gap: 8 },
  cmd: { flex: 1, fontSize: 13 },
});
