import { Pressable, StyleSheet, View } from "react-native";
import { Icon } from "./Icon";
import { Text } from "./Text";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import { MONO, useTheme } from "../theme";
import { useKeyboardCover } from "./useKeyboardHeight";

/** A message at the bottom, above the keyboard when it is up, with Undo when the action can be undone, Open for news, and × when it stays. */
export function Toast(props: { text: string; onUndo?: () => void; onOpen?: () => void; onClose?: () => void }) {
  const { colors } = useTheme();
  const insets = useSafeAreaInsets();
  const keyboard = useKeyboardCover();
  return (
    <View testID="toast" style={[styles.toast, { backgroundColor: colors.text, bottom: insets.bottom + keyboard + 16 }]}>
      {/* The role is on the text: on the box, which must stay open to reach Undo, screen readers miss it. */}
      <Text accessibilityRole="alert" style={[styles.text, { color: colors.bg }]}>
        {props.text}
      </Text>
      {props.onUndo ? (
        <Pressable accessibilityRole="button" onPress={props.onUndo} style={styles.undo}>
          <Text style={[styles.text, { color: colors.bg, fontWeight: "700" }]}>Undo</Text>
        </Pressable>
      ) : null}
      {props.onOpen ? (
        <Pressable accessibilityRole="button" onPress={props.onOpen} style={styles.undo}>
          <Text style={[styles.text, { color: colors.bg, fontWeight: "700" }]}>Open</Text>
        </Pressable>
      ) : null}
      {props.onClose ? (
        <Pressable accessibilityRole="button" accessibilityLabel="Close message" onPress={props.onClose} style={styles.close}>
          <Icon name="close" size={20} color={colors.bg} />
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
  close: { minWidth: 44, minHeight: 44, alignItems: "flex-end", justifyContent: "center" },
});
