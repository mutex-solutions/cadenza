/** The state of a page or a link in one word, with a dot: filled in the accent while it lets people in. */
import { StyleSheet, View } from "react-native";
import { MONO, useTheme } from "../../theme";
import { Text } from "../../ui/Text";

export function StateWord({ active, label }: { active: boolean; label: string }) {
  const { colors } = useTheme();
  return (
    <View style={styles.row}>
      <View style={[styles.dot, { backgroundColor: active ? colors.accent : colors.lineStrong }]} />
      <Text style={[styles.word, { color: active ? colors.text : colors.muted }]}>{label}</Text>
    </View>
  );
}

const styles = StyleSheet.create({
  row: { flexDirection: "row", alignItems: "center", gap: 6 },
  dot: { width: 8, height: 8, borderRadius: 4 },
  word: { fontFamily: MONO, fontSize: 13, lineHeight: 18, fontWeight: "600" },
});
