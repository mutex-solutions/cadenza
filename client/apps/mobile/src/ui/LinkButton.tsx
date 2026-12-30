import { Pressable, StyleSheet } from "react-native";
import { Text } from "./Text";
import { MONO, useTheme } from "../theme";

/** A text action in a cell: accent, or red for Sign out and Remove. */
export function LinkButton(props: {
  label: string;
  onPress: () => void;
  danger?: boolean;
  shrink?: boolean;
  /** Stand on the same edge as a cell's text when outside the group. */
  inset?: boolean;
  disabled?: boolean;
  accessibilityLabel?: string;
  testID?: string;
}) {
  const { colors } = useTheme();
  return (
    <Pressable
      testID={props.testID}
      accessibilityRole="button"
      accessibilityLabel={props.accessibilityLabel}
      accessibilityState={{ disabled: !!props.disabled }}
      disabled={props.disabled}
      onPress={props.onPress}
      hitSlop={6}
      style={({ pressed }) => [
        styles.link,
        props.shrink && { flexShrink: 1 },
        props.inset && { paddingHorizontal: 16 },
        { opacity: props.disabled ? 0.5 : pressed ? 0.6 : 1 },
      ]}
    >
      <Text style={[styles.text, { color: props.danger ? colors.danger : colors.accentInk }]}>{props.label}</Text>
    </Pressable>
  );
}

const styles = StyleSheet.create({
  link: { minHeight: 44, justifyContent: "center", paddingHorizontal: 2 },
  text: { fontFamily: MONO, fontSize: 13, fontWeight: "600" },
});
