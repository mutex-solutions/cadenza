import type { ReactNode } from "react";
import { StyleSheet } from "react-native";
import { Text } from "./Text";
import { MONO, useTheme } from "../theme";

/** A muted note under a group (the mock's `.set-note`). */
export function Note(props: { children: ReactNode; tone?: "error"; testID?: string }) {
  const { colors } = useTheme();
  return (
    <Text
      testID={props.testID}
      accessibilityLiveRegion={props.tone === "error" ? "polite" : undefined}
      style={[styles.note, { color: props.tone === "error" ? colors.danger : colors.muted }]}
    >
      {props.children}
    </Text>
  );
}

const styles = StyleSheet.create({
  note: { fontFamily: MONO, fontSize: 13, lineHeight: 20, paddingHorizontal: 4, paddingTop: 8 },
});
