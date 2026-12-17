import { Pressable, StyleSheet, Text } from "react-native";
import { MONO, useTheme } from "../theme";

/** A 48 dp tap target with a glyph; the label is what screen readers say. */
export function IconButton(props: { glyph: string; label: string; onPress: () => void; badge?: number; testID?: string }) {
  const { colors } = useTheme();
  const label = props.badge ? `${props.label}, ${props.badge} need${props.badge === 1 ? "s" : ""} you` : props.label;
  return (
    <Pressable
      testID={props.testID}
      accessibilityRole="button"
      accessibilityLabel={label}
      onPress={props.onPress}
      hitSlop={4}
      style={({ pressed }) => [styles.btn, { opacity: pressed ? 0.6 : 1 }]}
    >
      <Text style={[styles.glyph, { color: colors.text }]}>{props.glyph}</Text>
      {props.badge ? <Text style={[styles.badge, { color: colors.accentInk }]}>{props.badge}</Text> : null}
    </Pressable>
  );
}

const styles = StyleSheet.create({
  btn: { minWidth: 48, minHeight: 48, flexDirection: "row", alignItems: "center", justifyContent: "center", gap: 2 },
  glyph: { fontFamily: MONO, fontSize: 20 },
  badge: { fontFamily: MONO, fontSize: 12, fontWeight: "700" },
});
