import type { ReactNode } from "react";
import { StyleSheet } from "react-native";
import { LiveText } from "./spoken";
import { Text } from "./Text";
import { MONO, useTheme } from "../theme";

/** A muted note under a group; "strong" is a warning to read before acting, "done" says what an action did and is announced,
 * unless it is quiet because another line says it. */
export function Note(props: {
  children: ReactNode;
  tone?: "error" | "strong" | "done";
  quiet?: boolean;
  accessibilityLabel?: string;
  testID?: string;
}) {
  const { colors } = useTheme();
  const Line = (props.tone === "error" || props.tone === "done") && !props.quiet ? LiveText : Text;
  return (
    <Line
      testID={props.testID}
      accessibilityLabel={props.accessibilityLabel}
      style={[
        styles.note,
        { color: props.tone === "error" ? colors.danger : props.tone === "strong" ? colors.text : colors.muted },
        props.tone === "strong" && styles.strong,
      ]}
    >
      {props.children}
    </Line>
  );
}

const styles = StyleSheet.create({
  note: { fontFamily: MONO, fontSize: 13, lineHeight: 20, paddingHorizontal: 4, paddingTop: 8 },
  strong: { fontWeight: "700" },
});
