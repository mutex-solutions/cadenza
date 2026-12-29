import { StyleSheet, View } from "react-native";
import { Text } from "../ui/Text";
import { FermataIcon } from "../ui/Icon";
import { IconButton } from "../ui/IconButton";
import { MONO, useTheme } from "../theme";

/** The library's bar. `onNote` is the one tap to a new note. */
export function AppBar(props: { onAdd: () => void; onMore: () => void; onNote?: () => void }) {
  const { colors } = useTheme();
  return (
    <View testID="app-bar" style={styles.bar}>
      <View style={styles.brand} accessible accessibilityRole="header" accessibilityLabel="Cadenza">
        <FermataIcon size={19} color={colors.text} />
        {/* Larger, the name would push More off a phone's edge. */}
        <Text maxFontSizeMultiplier={1.55} style={[styles.name, { color: colors.text }]}>
          Cadenza
        </Text>
      </View>
      <View style={styles.fill} />
      {props.onNote ? <IconButton icon="pen" label="New note" onPress={props.onNote} testID="new-note" /> : null}
      <IconButton icon="plus" label="Add" onPress={props.onAdd} testID="add" />
      <IconButton icon="dots" label="More" onPress={props.onMore} testID="library-more" />
    </View>
  );
}

const styles = StyleSheet.create({
  bar: { flexDirection: "row", alignItems: "center", minHeight: 48, paddingHorizontal: 8, gap: 4 },
  brand: { flexDirection: "row", alignItems: "center", gap: 7, paddingLeft: 10 },
  name: { fontFamily: MONO, fontSize: 15, fontWeight: "700", letterSpacing: -0.15 },
  fill: { flex: 1 },
});
