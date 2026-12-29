import { StyleSheet, View } from "react-native";
import { S } from "@cadenza/strings";
import { MONO, useTheme } from "../../theme";
import { LinkButton } from "../../ui/LinkButton";
import { ErrorLine, readFirst } from "../../ui/spoken";

const EDGE = 12;

/**
 * Says over the foot of the list which source is away, so the rows stay where they are. `above` is what covers the
 * list's end already; onRoom gets how high it reaches above that.
 */
export function OfflineLine(props: { text: string; above: number; onRoom: (height: number) => void; onRetry: () => void }) {
  const { colors } = useTheme();
  return (
    <View
      onLayout={(e) => props.onRoom(e.nativeEvent.layout.height + EDGE)}
      style={[styles.box, { bottom: props.above + EDGE, backgroundColor: colors.sheet, borderColor: colors.line }]}
    >
      <ErrorLine testID="offline-line" error={props.text} style={[styles.text, { color: colors.muted }]} />
      <LinkButton label={S.library.retry} onPress={props.onRetry} testID="offline-again" />
    </View>
  );
}

const styles = StyleSheet.create({
  box: {
    position: "absolute",
    left: EDGE,
    right: EDGE,
    paddingHorizontal: 14,
    paddingVertical: 6,
    flexDirection: "row",
    flexWrap: "wrap",
    alignItems: "center",
    columnGap: 8,
    borderWidth: StyleSheet.hairlineWidth,
    borderRadius: 16,
  },
  text: { fontFamily: MONO, fontSize: 13, flexShrink: 1, ...readFirst },
});
