import { useEffect, useState } from "react";
import { StyleSheet } from "react-native";
import { codeComplete, normalizeCode } from "@cadenza/app-state";
import { useShell } from "../../app/shell";
import { errorText, useApp } from "../../context";
import { MONO, useTheme } from "../../theme";
import { Button } from "../../ui/Button";
import { Field } from "../../ui/Field";
import { Note } from "../../ui/Note";
import { Sheet } from "../../ui/Sheet";
import { Text } from "../../ui/Text";

/**
 * Pair a machine (the mock's `pairSheet`): run `cadenza login` on it, enter
 * the code it shows here. From Settings → Machines and the library's ⋯.
 */
export function PairSheet(props: { visible: boolean; onClose: () => void; onPaired?: () => void }) {
  const { colors } = useTheme();
  const { client } = useApp();
  const { toast } = useShell();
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
    <Sheet visible={props.visible} title="Pair a machine" onClose={props.onClose} testID="pair-sheet">
      <Text style={[styles.hint, { color: colors.text2 }]}>
        On the machine, run <Text style={styles.mono}>cadenza login</Text>. Enter the code it shows.
      </Text>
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
});
