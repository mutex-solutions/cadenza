import { StyleSheet, View } from "react-native";
import { Text } from "../../ui/Text";
import { S } from "@cadenza/strings";
import { MONO, useTheme } from "../../theme";

/** Larger, the title breaks inside its word on a phone and pushes the count off the edge. */
const MAX_SCALE = 2;

/** The library's title with the count beside it, `Library 12`; no count while the total is unknown. */
export function LibraryHeader(props: { total?: number; needsYou: number; compact?: boolean }) {
  const { colors } = useTheme();
  const label = `${S.library.title}${props.total === undefined ? "" : `, ${props.total}`}${props.needsYou ? `, ${props.needsYou} need${props.needsYou === 1 ? "s" : ""} you` : ""}`;
  return (
    <View style={[styles.wrap, props.compact && styles.compact]} accessible accessibilityRole="header" accessibilityLabel={label}>
      <Text maxFontSizeMultiplier={MAX_SCALE} style={[props.compact ? styles.small : styles.title, { color: colors.text }]}>
        {S.library.title}
      </Text>
      {props.total === undefined ? null : (
        <Text maxFontSizeMultiplier={MAX_SCALE} style={[styles.count, { color: colors.muted }]}>
          {props.total}
        </Text>
      )}
    </View>
  );
}

const styles = StyleSheet.create({
  wrap: { flexDirection: "row", flexWrap: "wrap", alignItems: "baseline", columnGap: 10, paddingHorizontal: 16, paddingTop: 4 },
  compact: { paddingTop: 2 },
  title: { fontFamily: MONO, fontSize: 28, lineHeight: 40, fontWeight: "700", letterSpacing: -0.84 },
  small: { fontFamily: MONO, fontSize: 17, lineHeight: 28, fontWeight: "700" },
  count: { fontFamily: MONO, fontSize: 15, fontWeight: "500" },
});
