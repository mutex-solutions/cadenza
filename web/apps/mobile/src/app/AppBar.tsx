import { StyleSheet, Text, View } from "react-native";
import { IconButton } from "../ui/IconButton";
import { MONO, useTheme } from "../theme";

/** The library's app bar: Cadenza, + (add) and ⋯ (the library menu). */
export function AppBar(props: { onAdd: () => void; onMore: () => void }) {
  const { colors } = useTheme();
  return (
    <View style={styles.bar}>
      <Text style={[styles.name, { color: colors.text }]} accessibilityRole="header">
        <Text style={{ color: colors.accentInk }} importantForAccessibility="no">
          ◠{" "}
        </Text>
        Cadenza
      </Text>
      <View style={styles.fill} />
      <IconButton glyph="+" label="Add" onPress={props.onAdd} testID="add" />
      <IconButton glyph="⋯" label="More" onPress={props.onMore} testID="library-more" />
    </View>
  );
}

const styles = StyleSheet.create({
  bar: { flexDirection: "row", alignItems: "center", minHeight: 52, paddingLeft: 14, paddingRight: 4 },
  name: { fontFamily: MONO, fontSize: 15, fontWeight: "700" },
  fill: { flex: 1 },
});
