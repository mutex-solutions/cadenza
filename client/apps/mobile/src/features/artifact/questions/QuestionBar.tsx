import { StyleSheet, View } from "react-native";
import { questionWords, waitingLine } from "@cadenza/app-state";
import { MONO, useTheme } from "../../../theme";
import { IconButton } from "../../../ui/IconButton";
import { LinkButton } from "../../../ui/LinkButton";
import { LiveText } from "../../../ui/spoken";
import { Text } from "../../../ui/Text";

/**
 * The bar that stays on top while you read a version with questions: where you are, how many are left, arrows to the
 * previous and next open one, and what waits to be sent. It holds no question itself.
 */
export function QuestionBar(props: {
  /** "3 of 16 · 13 left", or "All answered". Empty when only the queue needs a bar. */
  text: string;
  /** The text changed only because you scrolled: a screen reader doesn't say it. */
  quiet?: boolean;
  onPrevious?: () => void;
  onNext?: () => void;
  /** Opens the list of all questions. */
  onList: () => void;
  /** How many answers wait to be sent. */
  waiting: number;
  sending: boolean;
  /** Send all can't be used now. */
  held: boolean;
  error?: string;
  /** Why it can't be used, when that is no fault. */
  note?: string;
  onSendAll: () => void;
}) {
  const { colors } = useTheme();
  const { waiting } = props;
  return (
    <View testID="question-bar" style={[styles.bar, { backgroundColor: colors.bg, borderBottomColor: colors.line }]}>
      <View style={styles.row}>
        {props.onPrevious ? (
          <IconButton testID="question-previous" icon="back" label={questionWords.previous} onPress={props.onPrevious} />
        ) : null}
        {props.text ? (
          <LiveText testID="question-count" quiet={props.quiet} style={[styles.text, { color: colors.text }]}>
            {props.text}
          </LiveText>
        ) : null}
        {props.onNext ? <IconButton testID="question-next" icon="chev" label={questionWords.next} onPress={props.onNext} /> : null}
      </View>
      {waiting ? (
        <View style={styles.row}>
          <LinkButton
            testID="question-waiting"
            label={waitingLine(waiting)}
            accessibilityLabel={`${waitingLine(waiting)} to be sent. Show them`}
            onPress={props.onList}
          />
          <Text style={{ color: colors.muted }}>·</Text>
          <LinkButton
            testID="question-send-all"
            label={questionWords.sendAll}
            disabled={props.sending || props.held}
            onPress={props.onSendAll}
          />
        </View>
      ) : (
        <LinkButton testID="question-list" label={questionWords.questions} onPress={props.onList} />
      )}
      {props.error ? (
        <Text accessibilityRole="alert" style={[styles.error, { color: colors.danger }]}>
          {props.error}
        </Text>
      ) : null}
      {props.note ? <LiveText style={[styles.error, { color: colors.muted }]}>{props.note}</LiveText> : null}
    </View>
  );
}

const styles = StyleSheet.create({
  // Wraps on a narrow phone or with big text instead of cutting anything off.
  bar: {
    flexDirection: "row",
    flexWrap: "wrap",
    alignItems: "center",
    justifyContent: "space-between",
    columnGap: 12,
    paddingHorizontal: 12,
    paddingVertical: 2,
    borderBottomWidth: StyleSheet.hairlineWidth,
  },
  row: { flexDirection: "row", alignItems: "center", gap: 6 },
  error: { width: "100%", fontFamily: MONO, fontSize: 13, paddingBottom: 6 },
  text: { fontFamily: MONO, fontSize: 14, fontWeight: "600" },
});
