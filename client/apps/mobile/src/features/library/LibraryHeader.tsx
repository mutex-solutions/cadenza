import { StyleSheet, Text, View } from "react-native";
import { S } from "@cadenza/strings";
import { MONO, useTheme } from "../../theme";

/**
 * The library's title with the count beside it, `Library 12`, and no
 * summary line (plan §5.1). The app bar above it holds + and ⋯.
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
  wrap: { flexDirection: "row", alignItems: "baseline", gap: 8, paddingHorizontal: 14, paddingTop: 8, paddingBottom: 10 },
  compact: { paddingTop: 4, paddingBottom: 4 },
  title: { fontFamily: MONO, fontSize: 28, fontWeight: "700", letterSpacing: -0.8 },
  small: { fontFamily: MONO, fontSize: 17, fontWeight: "700" },
  count: { fontFamily: MONO, fontSize: 14 },
});
