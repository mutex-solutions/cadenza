import type { ReactNode } from "react";
import { Pressable, StyleSheet } from "react-native";
import { Text } from "./Text";
import { MONO, useTheme } from "../theme";
import { useShape } from "./shape";

/** A filter-line chip (Needs you, ★, Filter ▾); pressed reads as a toggle and fills with the accent. */
export function Chip(props: {
  label?: string;
  hint?: string;
  count?: number;
  pressed?: boolean;
  icon?: (color: string) => ReactNode;
  /** After the label (Filter's ▾). */
  trailing?: (color: string) => ReactNode;
  onPress: () => void;
  accessibilityLabel: string;
  menu?: boolean;
  disabled?: boolean;
  /** A suggestion beside a field, not a filter: lighter words. */
  quiet?: boolean;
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
      accessibilityState={{ ...(props.menu ? { expanded: false } : { selected: on }), ...(props.disabled && { disabled: true }) }}
      disabled={props.disabled}
      onPress={props.onPress}
      hitSlop={CHIP_SLOP}
      style={({ pressed }) => [
        styles.chip,
        {
          borderRadius: chipRadius,
          borderColor: on ? colors.accent : colors.line,
          opacity: props.disabled ? 0.5 : 1,
          backgroundColor: on ? colors.accent : pressed ? colors.surface : colors.sheet2,
        },
      ]}
    >
      {props.icon?.(on ? fg : colors.accent)}
      {props.label ? (
        <Text style={[styles.label, { color: props.quiet ? colors.text2 : fg }, props.quiet && styles.quiet]}>
          {props.hint ? (
            <>
              {props.label}
              <Text style={[styles.hint, { color: colors.muted }]}>{`\n${props.hint}`}</Text>
            </>
          ) : (
            props.label
          )}
        </Text>
      ) : null}
      {props.count !== undefined ? <Text style={[styles.count, { color: on ? fg : colors.muted }]}>{props.count}</Text> : null}
      {props.trailing?.(fg)}
    </Pressable>
  );
}

/**
 * The chip is drawn 32 pt tall; the slop makes the tap target 44 pt.
 * @internal Exported for its tests.
 */
export const CHIP_SLOP = { top: 6, bottom: 6, left: 2, right: 2 };

const styles = StyleSheet.create({
  chip: {
    maxWidth: "100%",
    flexDirection: "row",
    alignItems: "center",
    gap: 5,
    minHeight: 32,
    paddingHorizontal: 9,
    borderRadius: 4,
    borderWidth: 1,
  },
  // A long name wraps in its chip instead of running out of the row.
  label: { flexShrink: 1, fontFamily: MONO, fontSize: 13, fontWeight: "600" },
  hint: { fontFamily: MONO, fontSize: 12, fontWeight: "400" },
  quiet: { fontWeight: "400" },
  count: { fontFamily: MONO, fontSize: 11, fontWeight: "500" },
});
