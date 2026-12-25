import type { ReactNode } from "react";
import { StyleSheet } from "react-native";
import { LiveText } from "./spoken";
import { Text } from "./Text";
import { MONO, useTheme } from "../theme";

/** A line of feedback under a form, announced politely to screen readers; a quiet one isn't, like a countdown. */
export function Message(props: { kind?: "error" | "info"; quiet?: boolean; children: ReactNode }) {
  const { colors } = useTheme();
  const Line = props.quiet ? Text : LiveText;
  return <Line style={[styles.msg, { color: props.kind === "error" ? colors.danger : colors.muted }]}>{props.children}</Line>;
}

const styles = StyleSheet.create({
  msg: { fontFamily: MONO, fontSize: 13, lineHeight: 19, marginVertical: 2 },
});
