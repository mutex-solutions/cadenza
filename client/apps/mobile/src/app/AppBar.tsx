import { StyleSheet, View } from "react-native";
import { Text } from "../ui/Text";
import { FermataIcon } from "../ui/Icon";
import { IconButton } from "../ui/IconButton";
import { MONO, useTheme } from "../theme";

/** The library's app bar (the mock's `#lib-nav`): the fermata and Cadenza, + (add) and ⋯ (the library menu). */
export function AppBar(props: { onAdd: () => void; onMore: () => void }) {
  const { colors } = useTheme();
  return (
    <View style={styles.bar}>
      <View style={styles.brand} accessible accessibilityRole="header" accessibilityLabel="Cadenza">
        <FermataIcon size={19} color={colors.text} />
        <Text style={[styles.name, { color: colors.text }]}>Cadenza</Text>
      </View>
      <View style={styles.fill} />
      <IconButton icon="plus" label="Add" onPress={props.onAdd} testID="add" />
      <IconButton icon="dots" label="More" onPress={props.onMore} testID="library-more" />
    </View>
  );
}

const styles = StyleSheet.create({
  bar: { flexDirection: "row", alignItems: "center", height: 48, paddingHorizontal: 8, gap: 4 },
  brand: { flexDirection: "row", alignItems: "center", gap: 7, paddingLeft: 10 },
  name: { fontFamily: MONO, fontSize: 15, fontWeight: "700", letterSpacing: -0.15 },
  fill: { flex: 1 },
});
