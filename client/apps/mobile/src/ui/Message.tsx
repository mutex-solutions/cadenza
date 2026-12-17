import type { ReactNode } from "react";
import { StyleSheet, Text } from "react-native";
import { useTheme } from "../theme";

/** A line of feedback under a form, announced politely to screen readers. */
export function Message(props: { kind?: "error" | "info"; children: ReactNode }) {
  const { colors } = useTheme();
  return (
    <Text accessibilityLiveRegion="polite" style={[styles.msg, { color: props.kind === "error" ? colors.danger : colors.muted }]}>
      {props.children}
    </Text>
  );
}

const styles = StyleSheet.create({
  msg: { fontSize: 14, marginVertical: 6 },
});
