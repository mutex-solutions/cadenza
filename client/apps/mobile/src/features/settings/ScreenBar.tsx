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
  back: { minHeight: 48, justifyContent: "center", paddingHorizontal: 10 },
  text: { fontFamily: MONO, fontSize: 15 },
  title: { fontFamily: MONO, fontSize: 16, fontWeight: "700", marginLeft: 8 },
});
