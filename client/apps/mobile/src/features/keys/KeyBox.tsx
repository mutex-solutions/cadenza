import type { ReactNode } from "react";
import { StyleSheet, View } from "react-native";
import { MONO, useTheme } from "../../theme";
import { Text } from "../../ui/Text";

/** A box on a card. "once": a command as it stands. "time": something that goes on. */
export function KeyBox(props: { kind: "once" | "time"; label?: string; children: ReactNode; testID?: string }) {
  const { colors } = useTheme();
  const look = {
    once: { backgroundColor: colors.sheet2, borderColor: colors.line, borderLeftColor: colors.text, borderLeftWidth: 3 },
    time: { backgroundColor: colors.accentSoft, borderColor: colors.accent },
  }[props.kind];
  return (
    <View testID={props.testID} style={[styles.box, look]}>
      {props.label ? <Text style={[styles.label, { color: colors.text2 }]}>{props.label}</Text> : null}
      {props.children}
    </View>
  );
}

const styles = StyleSheet.create({
  box: { borderWidth: 1, borderRadius: 10, padding: 14, gap: 10 },
  label: { fontFamily: MONO, fontSize: 13, lineHeight: 18, marginBottom: -6 },
});
