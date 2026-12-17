import { StyleSheet, View } from "react-native";
import { useTheme } from "../theme";

/**
 * Cadenza's mark, the fermata (an arc over a dot, the ◠ in the app bar),
 * drawn large on an accent tile for the Welcome. Plain views, so it follows
 * the theme without an image per scheme.
 */
export function Fermata() {
  const { colors } = useTheme();
  return (
    <View style={[styles.tile, { backgroundColor: colors.accentSoft }]} accessible accessibilityRole="image" accessibilityLabel="Cadenza">
      <View style={[styles.arc, { borderColor: colors.accent }]} />
      <View style={[styles.dot, { backgroundColor: colors.accent }]} />
    </View>
  );
}

const styles = StyleSheet.create({
  tile: { width: 64, height: 64, borderRadius: 16, alignItems: "center", justifyContent: "center", alignSelf: "center" },
  arc: { width: 38, height: 19, borderTopLeftRadius: 19, borderTopRightRadius: 19, borderWidth: 4, borderBottomWidth: 0, marginTop: 6 },
  dot: { width: 9, height: 9, borderRadius: 4.5, marginTop: -4 },
});
