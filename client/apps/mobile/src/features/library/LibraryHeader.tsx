import { StyleSheet, View } from "react-native";
import { Text } from "../../ui/Text";
import { S } from "@cadenza/strings";
import { MONO, useTheme } from "../../theme";

/**
 * The library's title with the count beside it, `Library 12` (the mock's
 * `.lt`). The app bar above it holds + and ⋯.
 */
export function LibraryHeader(props: { total: number; needsYou: number; compact?: boolean }) {
  const { colors } = useTheme();
  const label = `${S.library.title}, ${props.total}${props.needsYou ? `, ${props.needsYou} need${props.needsYou === 1 ? "s" : ""} you` : ""}`;
  return (
    <View style={[styles.wrap, props.compact && styles.compact]} accessible accessibilityRole="header" accessibilityLabel={label}>
      <Text style={[props.compact ? styles.small : styles.title, { color: colors.text }]}>{S.library.title}</Text>
      <Text style={[styles.count, { color: colors.muted }]}>{props.total}</Text>
    </View>
  );
}

const styles = StyleSheet.create({
  wrap: { flexDirection: "row", alignItems: "baseline", gap: 10, paddingHorizontal: 16, paddingTop: 4 },
  compact: { paddingTop: 2 },
  title: { fontFamily: MONO, fontSize: 28, lineHeight: 40, fontWeight: "700", letterSpacing: -0.84 },
  small: { fontFamily: MONO, fontSize: 17, lineHeight: 28, fontWeight: "700" },
  count: { fontFamily: MONO, fontSize: 15, fontWeight: "500" },
});
