import type { ReactNode } from "react";
import { Pressable, StyleSheet } from "react-native";
import { Text } from "./Text";
import { MONO, useTheme } from "../theme";
import { useShape } from "./shape";

/**
 * A filter-line chip (the mock's `.fchip`): Needs you, ★, Filter ▾. Pressed
 * reads as a toggle and fills with the accent; icon sits before the label.
 */
export function Chip(props: {
  label?: string;
  count?: number;
  pressed?: boolean;
  icon?: (color: string) => ReactNode;
  /** After the label (Filter's ▾). */
  trailing?: (color: string) => ReactNode;
  onPress: () => void;
  accessibilityLabel: string;
  menu?: boolean;
  testID?: string;
}) {
  const { colors } = useTheme();
  const { chipRadius } = useShape();
  const on = !!props.pressed;
  const fg = on ? colors.accentText : colors.text;
  return (
    <Pressable
      testID={props.testID}
      accessibilityRole="button"
      accessibilityLabel={props.accessibilityLabel}
      accessibilityState={props.menu ? { expanded: false } : { selected: on }}
      onPress={props.onPress}
      hitSlop={CHIP_SLOP}
      style={({ pressed }) => [
        styles.chip,
        {
          borderRadius: chipRadius,
          borderColor: on ? colors.accent : colors.line,
          backgroundColor: on ? colors.accent : pressed ? colors.surface : colors.sheet2,
        },
      ]}
    >
      {props.icon?.(on ? fg : colors.accent)}
      {props.label ? <Text style={[styles.label, { color: fg }]}>{props.label}</Text> : null}
      {props.count !== undefined ? <Text style={[styles.count, { color: on ? fg : colors.muted }]}>{props.count}</Text> : null}
      {props.trailing?.(fg)}
    </Pressable>
  );
}

/**
 * The chip is drawn 32 pt tall like the mock; the slop makes the tap target 44 pt.
 * @internal Exported for its tests.
 */
export const CHIP_SLOP = { top: 6, bottom: 6, left: 2, right: 2 };

const styles = StyleSheet.create({
  chip: { flexDirection: "row", alignItems: "center", gap: 5, height: 32, paddingHorizontal: 9, borderRadius: 4, borderWidth: 1 },
  label: { fontFamily: MONO, fontSize: 13, fontWeight: "600" },
  count: { fontFamily: MONO, fontSize: 11, fontWeight: "500" },
});
