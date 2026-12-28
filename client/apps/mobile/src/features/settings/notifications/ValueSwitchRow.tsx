import { Pressable, StyleSheet, useWindowDimensions, View } from "react-native";
import { MONO, useTheme } from "../../../theme";
import { Icon } from "../../../ui/Icon";
import { SwitchTrack } from "../../../ui/SwitchTrack";
import { Text } from "../../../ui/Text";
import { useLargeText, useTextScale } from "../../../ui/useLargeText";

/** A switch whose value opens a sheet: two things to press in one row. */
export function ValueSwitchRow(props: {
  title: string;
  value: string;
  on: boolean;
  /** The value is not one that can be said here. */
  noValue?: boolean;
  disabled?: boolean;
  onChange: (on: boolean) => void;
  onOpen: () => void;
}) {
  const { colors } = useTheme();
  const { width } = useWindowDimensions();
  const scale = useTextScale();
  // Leave room for the switch and spacing, then at least one whole word beside the times and chevron.
  const large = useLargeText() || width < 145 + 165 * scale;
  const says = props.on && !props.noValue;
  const value = (
    <Pressable
      testID="quiet-times"
      accessibilityRole="button"
      accessibilityLabel={`${props.title}, ${props.value}`}
      // It keeps its place while the switch is off.
      accessibilityElementsHidden={!says}
      importantForAccessibility={says ? "auto" : "no-hide-descendants"}
      disabled={!says || props.disabled}
      onPress={props.onOpen}
      style={[styles.value, large && styles.ownLine, { opacity: says ? 1 : 0 }]}
    >
      <Text style={[styles.valueText, { color: colors.muted }]}>{props.value}</Text>
      <Icon name="chev" size={18 * scale} color={colors.muted} />
    </Pressable>
  );
  return (
    <View style={[styles.duo, large && styles.wrap]}>
      <Text style={[styles.title, styles.grow, { color: colors.text }]} accessibilityElementsHidden importantForAccessibility="no">
        {props.title}
      </Text>
      {large ? null : value}
      <Pressable
        testID="quiet"
        accessibilityRole="switch"
        accessibilityLabel={props.title}
        accessibilityState={{ checked: props.on, disabled: !!props.disabled }}
        disabled={props.disabled}
        onPress={() => props.onChange(!props.on)}
        style={styles.switch}
      >
        <SwitchTrack value={props.on} disabled={props.disabled} />
      </Pressable>
      {large ? value : null}
    </View>
  );
}

const styles = StyleSheet.create({
  // The same 50 as every row: its two buttons are 44 high themselves.
  duo: { flexDirection: "row", alignItems: "center", gap: 8, minHeight: 50, paddingVertical: 3, paddingHorizontal: 16 },
  wrap: { flexWrap: "wrap" },
  title: { fontFamily: MONO, fontSize: 16, lineHeight: 22 },
  grow: { flex: 1, flexBasis: "auto" },
  value: { flexDirection: "row", alignItems: "center", gap: 6, minHeight: 44, paddingHorizontal: 4 },
  ownLine: { flexBasis: "100%", justifyContent: "flex-end" },
  valueText: { fontFamily: MONO, fontSize: 15, lineHeight: 21 },
  switch: { minHeight: 44, minWidth: 51, justifyContent: "center", alignItems: "flex-end" },
});
