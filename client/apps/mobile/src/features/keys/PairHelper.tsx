import { useState } from "react";
import { StyleSheet, View } from "react-native";
import { computerName, pairingWords, type Computer } from "@cadenza/key-card";
import { agentKeys } from "@cadenza/strings/agentKeys";
import { MONO, useTheme } from "../../theme";
import { Button } from "../../ui/Button";
import { Checkbox } from "../../ui/Checkbox";
import { Field } from "../../ui/Field";
import { Note } from "../../ui/Note";
import { Sheet } from "../../ui/Sheet";
import { Text } from "../../ui/Text";

/** The words of one computer, to compare with its own screen, and the name the person gives it. */
export function PairHelper(props: {
  computer: Computer;
  words: string[];
  busy: boolean;
  error: string;
  onSame: (name: string, oneLogin: boolean) => void;
  onClose: () => void;
}) {
  const { colors } = useTheme();
  const { computer: c, words } = props;
  const [name, setName] = useState(c.name);
  const [oneLogin, setOneLogin] = useState(false);
  const allow = c.row.state === "blocked" ? agentKeys.allowAgain : agentKeys.allow;
  return (
    <Sheet
      visible
      title={agentKeys.compare}
      onClose={props.onClose}
      testID="pair-helper"
      footer={
        <>
          {props.error ? <Note tone="error">{props.error}</Note> : null}
          <Button
            title={allow(computerName(name) || c.name)}
            kind="primary"
            busy={props.busy}
            onPress={() => props.onSame(name, oneLogin)}
          />
        </>
      }
    >
      {c.warn !== "no" ? <Note tone="strong">{(c.warn === "yes" ? agentKeys.admin : agentKeys.unknown).title(c.name)}</Note> : null}
      <Note>{pairingWords.where(c.name)}</Note>
      <Text style={[styles.mono, { color: colors.text }]} selectable>
        {pairingWords.command}
      </Text>
      <View style={styles.words}>
        {words.map((word, i) => (
          <Text key={i} style={[styles.word, { color: colors.text, backgroundColor: colors.sheet2 }]}>
            {`${i + 1}  ${word}`}
          </Text>
        ))}
      </View>
      <Note>{pairingWords.compare}</Note>
      {c.pair ? <Note>{pairingWords.belongs(c.pair.user, c.pair.server)}</Note> : null}
      <Field label={agentKeys.computer} value={name} onChangeText={setName} maxLength={120} autoCorrect={false} />
      <Checkbox label={pairingWords.oneLogin} checked={oneLogin} onChange={setOneLogin} />
      <Note>{pairingWords.oneLoginHint}</Note>
    </Sheet>
  );
}

const styles = StyleSheet.create({
  mono: { fontFamily: MONO, fontSize: 15, fontWeight: "600", paddingHorizontal: 4 },
  words: { flexDirection: "row", flexWrap: "wrap", gap: 6 },
  word: { fontFamily: MONO, fontSize: 17, lineHeight: 26, fontWeight: "600", padding: 8, borderRadius: 8, flexGrow: 1, flexBasis: 140 },
});
