import { Pressable, StyleSheet, View } from "react-native";
import { S } from "@cadenza/strings";
import { MONO, useTheme } from "../theme";
import { Icon } from "./Icon";
import { Text } from "./Text";

/** Says an artifact is archived, and by which agent and when, with Restore beside it. */
export function ArchivedLine(props: { text: string; title: string; onRestore: () => void; testID?: string }) {
  const { colors } = useTheme();
  return (
    <View style={styles.line} testID={props.testID}>
      <Icon name="dl" size={14} color={colors.muted} />
      <Text style={[styles.text, { color: colors.muted }]}>{props.text}</Text>
      <Pressable
        accessibilityRole="button"
        accessibilityLabel={`${S.menu.restore} ${props.title}`}
        onPress={props.onRestore}
        hitSlop={{ top: 6, bottom: 6, left: 8, right: 8 }}
        style={({ pressed }) => [styles.button, { opacity: pressed ? 0.6 : 1 }]}
      >
        <Text style={[styles.action, { color: colors.accentInk }]}>{S.menu.restore}</Text>
      </Pressable>
    </View>
  );
}

const styles = StyleSheet.create({
  line: { flexDirection: "row", alignItems: "center", gap: 6 },
  text: { flex: 1, minWidth: 0, fontFamily: MONO, fontSize: 12, lineHeight: 16 },
  button: { minHeight: 32, justifyContent: "center" },
  action: { fontFamily: MONO, fontSize: 13, lineHeight: 18, fontWeight: "600" },
});
