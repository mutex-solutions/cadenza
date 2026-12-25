import type { ReactNode } from "react";
import { Pressable, StyleSheet, View } from "react-native";
import { questionWords, type Goes } from "@cadenza/app-state";
import { MONO, useTheme } from "../../../theme";
import { LinkButton } from "../../../ui/LinkButton";
import { Text } from "../../../ui/Text";
import { RecipientLine } from "../Recipient";

/** One row of the question list: what it is about, what is said about it, and its actions. */
export function Row(props: { title: string; line: string; onPress?: () => void; below?: ReactNode; children?: ReactNode }) {
  const { colors } = useTheme();
  const words = (
    <>
      <Text numberOfLines={3} style={[styles.title, { color: colors.text }]}>
        {props.title}
      </Text>
      {props.line ? (
        <Text numberOfLines={3} style={[styles.line, { color: colors.text2 }]}>
          {props.line}
        </Text>
      ) : null}
    </>
  );
  return (
    <View testID="question-row" style={[styles.row, { borderBottomColor: colors.line }]}>
      {props.onPress ? (
        <Pressable accessibilityRole="button" onPress={props.onPress} style={styles.words}>
          {words}
        </Pressable>
      ) : (
        <View style={styles.words}>{words}</View>
      )}
      {props.below}
      {props.children ? <View style={styles.links}>{props.children}</View> : null}
    </View>
  );
}

/** Something that waits to be sent: who gets it, Change and Take out. */
export function WaitingRow(props: {
  title: string;
  line: string;
  goes: Goes;
  onGoes: (session: string) => void;
  onPress?: () => void;
  onChange: () => void;
  onTakeOut: () => void;
  /** It is on its way. */
  busy: boolean;
}) {
  const { title, goes } = props;
  const to = <RecipientLine who={goes.who} sessionId={goes.sessionId} pick={props.onGoes} />;
  return (
    <Row title={title} line={props.line} onPress={props.onPress} below={to}>
      <LinkButton
        label={questionWords.change}
        accessibilityLabel={`${questionWords.change}: ${title}`}
        disabled={props.busy}
        onPress={props.onChange}
      />
      <LinkButton
        label={questionWords.takeOut}
        accessibilityLabel={`${questionWords.takeOut}: ${title}`}
        disabled={props.busy}
        onPress={props.onTakeOut}
      />
    </Row>
  );
}

const styles = StyleSheet.create({
  row: { borderBottomWidth: StyleSheet.hairlineWidth, paddingBottom: 6 },
  words: { minHeight: 44, justifyContent: "center", gap: 2 },
  title: { fontFamily: MONO, fontSize: 15, lineHeight: 21 },
  line: { fontFamily: MONO, fontSize: 13, lineHeight: 19 },
  links: { flexDirection: "row", gap: 20 },
});
