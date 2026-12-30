/** A request whose computer was not compared on this phone, or was removed: its computer, when, and how it stands. Nothing else. */
import { StyleSheet, View } from "react-native";
import type { CardView } from "@cadenza/app-state/keys/card";
import { veiledFace } from "@cadenza/app-state/keys/receipt";
import { agentKeys, keptText } from "@cadenza/strings/agentKeys";
import { errorText } from "../../context";
import { Button } from "../../ui/Button";
import { Message } from "../../ui/Message";
import { KeyHead } from "./KeyHead";
import { Plain } from "./KeyLines";
import { useNow } from "./useNow";

const words = agentKeys.veiled;

export function KeyVeiled(props: {
  known: NonNullable<CardView["known"]>;
  busy: boolean;
  error?: unknown;
  onRefuse: () => void;
  onStop: () => void;
  onCompare: () => void;
}) {
  const { known, busy } = props;
  const face = veiledFace(known, useNow());
  const changed = known.veil === "changed";
  const compare = known.veil === "compare" || changed;
  return (
    <View testID="key-veiled" style={styles.card}>
      <KeyHead above={face.above} name={face.title} below={face.below} />
      {changed ? (
        <Message kind="error">{words.changed(known.computer)}</Message>
      ) : (
        <Plain strong>
          {face.removed ? words.removed(known.computer) : compare ? words.first : words[known.veil === "update" ? "update" : "broken"]}
        </Plain>
      )}
      {props.error ? <Message kind="error">{errorText(props.error)}</Message> : null}
      <View style={styles.buttons}>
        {face.refuse ? <Button title={agentKeys.card.refuse} grow onPress={props.onRefuse} disabled={busy} /> : null}
        {face.stop ? <Button title={agentKeys.receipt.stop} grow onPress={props.onStop} disabled={busy} /> : null}
        {compare ? <Button title={words.compare} kind={changed ? undefined : "primary"} grow onPress={props.onCompare} /> : null}
      </View>
      {face.kept ? <Plain>{keptText(face.kept, known.computer)}</Plain> : null}
    </View>
  );
}

const styles = StyleSheet.create({
  card: { gap: 16 },
  buttons: { flexDirection: "row", flexWrap: "wrap", gap: 8 },
});
