import { Pressable, StyleSheet, Text, View } from "react-native";
import { MONO, useTheme } from "../../theme";

/** The bar of a pushed screen: ‹ Back and the screen's name. */
export function ScreenBar(props: { title: string; onBack: () => void }) {
  const { colors } = useTheme();
  return (
    <View style={[styles.bar, { borderBottomColor: colors.line }]}>
      <Pressable testID="back" accessibilityRole="button" accessibilityLabel="Back" onPress={props.onBack} style={styles.back}>
        <Text style={[styles.text, { color: colors.text }]}>‹ Back</Text>
      </Pressable>
      <Text accessibilityRole="header" style={[styles.title, { color: colors.text }]}>
        {props.title}
      </Text>
    </View>
  );
}

const styles = StyleSheet.create({
  bar: { flexDirection: "row", alignItems: "center", minHeight: 52, borderBottomWidth: StyleSheet.hairlineWidth, paddingHorizontal: 4 },
  back: { minHeight: 48, justifyContent: "center", paddingHorizontal: 10, flexShrink: 0 },
  text: { fontFamily: MONO, fontSize: 15 },
  // Shrinks and wraps beside Back: a long name (Sign in to cadenza.mutex.solutions) on a Fold cover with large text.
  title: { fontFamily: MONO, fontSize: 16, fontWeight: "700", marginLeft: 8, marginRight: 10, paddingVertical: 8, flexShrink: 1 },
});
