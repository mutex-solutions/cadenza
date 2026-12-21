import type { ReactNode } from "react";
import { StyleSheet } from "react-native";
import { Text } from "./Text";
import { MONO, useTheme } from "../theme";

/** A muted note under a group; "strong" is a warning to read before acting. */
export function Note(props: { children: ReactNode; tone?: "error" | "strong"; testID?: string }) {
  const { colors } = useTheme();
  return (
    <Text
      testID={props.testID}
      accessibilityLiveRegion={props.tone === "error" ? "polite" : undefined}
      style={[
        styles.note,
        { color: props.tone === "error" ? colors.danger : props.tone === "strong" ? colors.text : colors.muted },
        props.tone === "strong" && styles.strong,
      ]}
    >
      {props.children}
    </Text>
  );
}

const styles = StyleSheet.create({
  note: { fontFamily: MONO, fontSize: 13, lineHeight: 20, paddingHorizontal: 4, paddingTop: 8 },
  strong: { fontWeight: "700" },
});
