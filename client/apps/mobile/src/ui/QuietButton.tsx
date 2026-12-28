import type { ReactNode } from "react";
import { ActivityIndicator, Pressable, StyleSheet } from "react-native";
import { MONO, useTheme } from "../theme";
import { buttonColors } from "./Button";
import { Text } from "./Text";

/** An outlined button as wide as its place: Done, Keep it. "danger" is its red form, "sure" the red one that does it. */
export function QuietButton(props: {
  title: string;
  onPress: () => void;
  kind?: "quiet" | "danger" | "sure";
  disabled?: boolean;
  busy?: boolean;
  grow?: boolean;
  /** Drawn instead of the title, which stays its spoken name. */
  children?: ReactNode;
  testID?: string;
}) {
  const { colors, scheme } = useTheme();
  const off = !!props.disabled || !!props.busy;
  const kind = props.kind ?? "quiet";
  const sure = buttonColors(colors, scheme, "danger", false);
  const color = kind === "sure" ? sure.fg : props.disabled ? colors.muted : kind === "danger" ? colors.danger : colors.text;
  const border = kind === "quiet" ? (props.disabled ? colors.line : colors.edge) : colors.danger;
  return (
    <Pressable
      testID={props.testID}
      accessibilityRole="button"
      accessibilityLabel={props.title}
      accessibilityState={{ disabled: off, busy: !!props.busy }}
      disabled={off}
      onPress={props.onPress}
      style={({ pressed }) => [
        styles.button,
        props.grow && styles.grow,
        { borderColor: border, backgroundColor: kind === "sure" ? sure.bg : pressed ? colors.sheet2 : "transparent" },
      ]}
    >
      {props.busy ? <ActivityIndicator color={color} /> : (props.children ?? <Text style={[styles.text, { color }]}>{props.title}</Text>)}
    </Pressable>
  );
}

const styles = StyleSheet.create({
  button: {
    minHeight: 52,
    borderWidth: 1,
    borderRadius: 16,
    paddingHorizontal: 18,
    paddingVertical: 8,
    flexDirection: "row",
    gap: 8,
    alignItems: "center",
    justifyContent: "center",
  },
  grow: { flex: 1 },
  text: { fontFamily: MONO, fontSize: 16, fontWeight: "600", textAlign: "center", flexShrink: 1 },
});
