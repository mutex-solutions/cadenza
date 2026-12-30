import { StyleSheet, View } from "react-native";
import * as Clipboard from "expo-clipboard";
import { answerWords, askedText, onSpots, type Unsent } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { useShell } from "../../app/shell";
import { htmlToText } from "../../lib/text";
import { SANS, useTheme } from "../../theme";
import { Button } from "../../ui/Button";
import { Text } from "../../ui/Text";
import { req } from "./requestCard";
import { useWordsStore } from "./useWords";
import { LiveText } from "../../ui/spoken";

/** Words written for a question, or a comment, that can't be sent any more: why, and the words to copy. */
export function UnsentCard({ unsent }: { unsent: Unsent }) {
  const { colors } = useTheme();
  const { toast } = useShell();
  const store = useWordsStore();
  const asked = unsent.question ? htmlToText(askedText(unsent.question)) : answerWords.yourComment;
  return (
    <View testID="unsent-card" style={[req.card, { backgroundColor: colors.accentSoft, borderLeftColor: colors.accent }]}>
      <Text style={[req.head, { color: colors.accentInk }]}>{answerWords.notSent}</Text>
      {asked ? <Text style={[styles.asked, { color: colors.text }]}>{asked}</Text> : null}
      <LiveText style={[req.small, { color: colors.text2 }]}>{unsent.why}</LiveText>
      <Text selectable style={[req.body, { color: colors.text }]}>
        {unsent.text}
      </Text>
      <View style={req.actions}>
        <Button title="Discard" size="small" grow onPress={() => onSpots(store).keep(unsent.key, {})} />
        <Button
          title="Copy"
          kind="accent"
          size="small"
          grow
          onPress={() => void Clipboard.setStringAsync(unsent.text).then(() => toast(S.toast.copied))}
        />
      </View>
    </View>
  );
}

const styles = StyleSheet.create({ asked: { fontFamily: SANS, fontSize: 17, lineHeight: 24 } });
