import { Pressable, StyleSheet, Text } from "react-native";
import { MONO, useTheme } from "../theme";

/** A filter-line chip: Needs you, ★, Filter ▾ (plan §5.1). pressed reads as a toggle. */
export function Chip(props: {
  label: string;
  count?: number;
  pressed?: boolean;
  onPress: () => void;
  accessibilityLabel: string;
  menu?: boolean;
  testID?: string;
}) {
  const { colors } = useTheme();
  const on = !!props.pressed;
  return (
    <Pressable
      testID={props.testID}
      accessibilityRole="button"
      accessibilityLabel={props.accessibilityLabel}
      accessibilityState={props.menu ? { expanded: false } : { selected: on }}
      onPress={props.onPress}
      style={({ pressed }) => [
        styles.chip,
        {
          borderColor: on ? colors.accent : colors.line,
          backgroundColor: on ? colors.accentSoft : pressed ? colors.surface : colors.sheet,
        },
      ]}
    >
      <Text style={[styles.label, { color: on ? colors.accentInk : colors.text }]}>{props.label}</Text>
      {props.count !== undefined ? <Text style={[styles.count, { color: colors.muted }]}>{props.count}</Text> : null}
    </Pressable>
  );
}

const styles = StyleSheet.create({
  chip: { flexDirection: "row", alignItems: "center", gap: 6, minHeight: 44, paddingHorizontal: 12, borderRadius: 4, borderWidth: 1 },
  label: { fontFamily: MONO, fontSize: 13, fontWeight: "700" },
  count: { fontFamily: MONO, fontSize: 12 },
});
