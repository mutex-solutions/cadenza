import { Pressable, StyleSheet, View } from "react-native";
import { Text } from "./Text";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import { MONO, useTheme } from "../theme";
import { useKeyboardCover } from "./useKeyboardHeight";

/** A message at the bottom, above the keyboard when it is up, announced to screen readers, with Undo when the action can be undone. */
export function Toast(props: { text: string; onUndo?: () => void }) {
  const { colors } = useTheme();
  const insets = useSafeAreaInsets();
  const keyboard = useKeyboardCover();
  return (
    <View
      testID="toast"
      accessibilityLiveRegion="polite"
      style={[styles.toast, { backgroundColor: colors.text, bottom: insets.bottom + keyboard + 16 }]}
    >
      {/* The role is on the text: on the box, which must stay open to reach Undo, screen readers miss it. */}
      <Text accessibilityRole="alert" style={[styles.text, { color: colors.bg }]}>
        {props.text}
      </Text>
      {props.onUndo ? (
        <Pressable accessibilityRole="button" onPress={props.onUndo} style={styles.undo}>
          <Text style={[styles.text, { color: colors.bg, fontWeight: "700" }]}>Undo</Text>
        </Pressable>
      ) : null}
    </View>
  );
}

const styles = StyleSheet.create({
  toast: {
    position: "absolute",
    left: 12,
    right: 12,
    borderRadius: 8,
    paddingHorizontal: 14,
    minHeight: 48,
    flexDirection: "row",
    alignItems: "center",
  },
  text: { fontFamily: MONO, fontSize: 14, flexShrink: 1 },
  undo: { marginLeft: "auto", minHeight: 44, justifyContent: "center", paddingLeft: 16 },
});
