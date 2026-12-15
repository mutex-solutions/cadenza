import { Pressable, StyleSheet, Text, View } from "react-native";
import { MONO, useTheme } from "../theme";

/**
 * One row in a sheet: a menu item, a radio option or a switch.
 * kind "radio" and "switch" read their state to screen readers.
 */
export function SheetItem(props: {
  label: string;
  hint?: string;
  onPress: () => void;
  kind?: "item" | "radio" | "switch";
  checked?: boolean;
  danger?: boolean;
  disabled?: boolean;
  testID?: string;
}) {
  const { colors } = useTheme();
  const kind = props.kind ?? "item";
  const role = kind === "radio" ? "radio" : kind === "switch" ? "switch" : "menuitem";
  const mark = kind === "radio" ? (props.checked ? "●" : "○") : kind === "switch" ? (props.checked ? "[on]" : "[off]") : "";
  return (
    <Pressable
      testID={props.testID}
      accessibilityRole={role}
      accessibilityLabel={props.hint ? `${props.label}, ${props.hint}` : props.label}
      accessibilityState={{ checked: kind === "item" ? undefined : !!props.checked, disabled: !!props.disabled }}
      disabled={props.disabled}
      onPress={props.onPress}
      style={({ pressed }) => [
        styles.row,
        { backgroundColor: pressed ? colors.surface : "transparent", opacity: props.disabled ? 0.5 : 1 },
      ]}
    >
      <View style={styles.text}>
        <Text style={[styles.label, { color: props.danger ? colors.danger : colors.text }]}>{props.label}</Text>
        {props.hint ? <Text style={[styles.hint, { color: colors.muted }]}>{props.hint}</Text> : null}
      </View>
      {mark ? (
        <Text style={[styles.mark, { color: props.checked ? colors.accentInk : colors.muted }]} importantForAccessibility="no">
          {mark}
        </Text>
      ) : null}
    </Pressable>
  );
}

const styles = StyleSheet.create({
  row: { flexDirection: "row", alignItems: "center", minHeight: 48, paddingHorizontal: 8, borderRadius: 4, gap: 12 },
  text: { flex: 1, paddingVertical: 8 },
  label: { fontFamily: MONO, fontSize: 15 },
  hint: { fontFamily: MONO, fontSize: 12, marginTop: 2 },
  mark: { fontFamily: MONO, fontSize: 13 },
});
