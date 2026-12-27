import { Pressable, StyleSheet, View } from "react-native";
import { MONO, useTheme } from "../theme";
import { Icon } from "./Icon";
import { Text } from "./Text";

/** A box to tick, with its label beside it. */
export function Checkbox(props: { label: string; checked: boolean; onChange: (checked: boolean) => void; testID?: string }) {
  const { colors } = useTheme();
  return (
    <Pressable
      testID={props.testID}
      accessibilityRole="checkbox"
      accessibilityLabel={props.label}
      accessibilityState={{ checked: props.checked }}
      onPress={() => props.onChange(!props.checked)}
      style={styles.row}
    >
      <View
        style={[
          styles.box,
          props.checked
            ? { backgroundColor: colors.accent, borderColor: colors.accent }
            : { backgroundColor: colors.sheet, borderColor: colors.muted },
        ]}
      >
        {props.checked ? <Icon name="check" size={16} color={colors.accentText} strokeWidth={2.8} /> : null}
      </View>
      <Text style={[styles.label, { color: colors.text }]}>{props.label}</Text>
    </Pressable>
  );
}

const styles = StyleSheet.create({
  row: { flexDirection: "row", alignItems: "center", gap: 12, minHeight: 44 },
  box: { width: 24, height: 24, borderRadius: 6, borderWidth: 1.5, alignItems: "center", justifyContent: "center" },
  label: { flex: 1, fontFamily: MONO, fontSize: 16, lineHeight: 22 },
});
