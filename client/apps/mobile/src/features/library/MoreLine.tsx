import { Pressable, StyleSheet, View } from "react-native";
import type { LibraryRow } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { MONO, useTheme } from "../../theme";
import { Text } from "../../ui/Text";

/** Under a box of five: "Show 5 more" opens the next ones in the same place, "Show fewer" closes them again. */
export function MoreLine(props: {
  row: Extract<LibraryRow, { kind: "more" }>;
  /** What the box is, for a screen reader: "Claude Code shop-web". */
  where: string;
  onMore: () => void;
  onFewer: () => void;
  /** Turns the filter Needs you on, which lists every one. */
  onAll: () => void;
}) {
  const { row, where } = props;
  return (
    <View style={styles.line}>
      {row.more ? (
        <Action testID={`more-${row.key}`} label={S.library.showMore(row.more)} where={where} onPress={props.onMore} strong />
      ) : null}
      {row.all ? <Action testID={`all-${row.key}`} label={S.library.showAll(row.all)} where={where} onPress={props.onAll} strong /> : null}
      {row.fewer ? <Action testID={`fewer-${row.key}`} label={S.library.showFewer} where={where} onPress={props.onFewer} /> : null}
    </View>
  );
}

function Action(props: { testID: string; label: string; where: string; strong?: boolean; onPress: () => void }) {
  const { colors } = useTheme();
  return (
    <Pressable
      testID={props.testID}
      accessibilityRole="button"
      accessibilityLabel={props.where ? S.library.showIn(props.label, props.where) : props.label}
      onPress={props.onPress}
      style={({ pressed }) => [styles.action, pressed && styles.pressed]}
    >
      <Text style={[styles.text, { color: props.strong ? colors.accentInk : colors.text2 }]}>{props.label}</Text>
    </Pressable>
  );
}

const styles = StyleSheet.create({
  line: { flexDirection: "row", flexWrap: "wrap", paddingHorizontal: 18, columnGap: 8 },
  action: { minHeight: 48, minWidth: 48, justifyContent: "center", paddingHorizontal: 12 },
  pressed: { opacity: 0.6 },
  text: { fontFamily: MONO, fontSize: 14, lineHeight: 20, fontWeight: "600" },
});
