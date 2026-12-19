import { StyleSheet, View } from "react-native";
import { Text } from "../../ui/Text";
import { MONO, useTheme } from "../../theme";

/** An empty or offline library (the mock's `.empty`): one bold line and what to do about it. */
export function EmptyState(props: { title: string; body?: string; tone?: "offline"; testID?: string }) {
  const { colors } = useTheme();
  return (
    <View testID={props.testID} style={styles.wrap} accessible accessibilityLiveRegion="polite">
      <Text style={[styles.b, { color: props.tone === "offline" ? colors.danger : colors.text }]}>{props.title}</Text>
      {props.body ? <Text style={[styles.span, { color: colors.text2 }]}>{props.body}</Text> : null}
    </View>
  );
}

const styles = StyleSheet.create({
  wrap: { paddingVertical: 48, paddingHorizontal: 24, gap: 4 },
  b: { fontFamily: MONO, fontSize: 17, lineHeight: 24, fontWeight: "600" },
  span: { fontFamily: MONO, fontSize: 15, lineHeight: 22 },
});
