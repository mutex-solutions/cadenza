/** A page's state in one word, with a dot: filled in the accent while anybody can open it. */
import { StyleSheet, View } from "react-native";
import { pageStateLabels, type pageState } from "@cadenza/app-state";
import { MONO, useTheme } from "../../theme";
import { Text } from "../../ui/Text";

export function StateWord({ state }: { state: ReturnType<typeof pageState> }) {
  const { colors } = useTheme();
  const active = state === "active";
  return (
    <View style={styles.row}>
      <View style={[styles.dot, { backgroundColor: active ? colors.accent : colors.lineStrong }]} />
      <Text style={[styles.word, { color: active ? colors.text : colors.muted }]}>{pageStateLabels[state]}</Text>
    </View>
  );
}

const styles = StyleSheet.create({
  row: { flexDirection: "row", alignItems: "center", gap: 6 },
  dot: { width: 8, height: 8, borderRadius: 4 },
  word: { fontFamily: MONO, fontSize: 13, lineHeight: 18, fontWeight: "600" },
});
