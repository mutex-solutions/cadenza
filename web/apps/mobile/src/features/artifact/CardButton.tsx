import { ActivityIndicator, Pressable, StyleSheet, Text } from "react-native";
import { MONO, useTheme } from "../../theme";

/** A button on a request card: primary (Send, Approve, Allow) or quiet. */
export function CardButton(props: {
  label: string;
  onPress: () => void;
  primary?: boolean;
  busy?: boolean;
  disabled?: boolean;
  testID?: string;
}) {
  const { colors } = useTheme();
  const off = props.disabled || props.busy;
  return (
    <Pressable
      testID={props.testID}
      accessibilityRole="button"
      accessibilityState={{ disabled: !!off, busy: !!props.busy }}
      disabled={off}
      onPress={props.onPress}
      style={({ pressed }) => [
        styles.btn,
        {
          backgroundColor: props.primary ? (off ? colors.surface : colors.accent) : "transparent",
          borderColor: props.primary ? "transparent" : colors.lineStrong,
          opacity: pressed ? 0.7 : 1,
        },
      ]}
    >
      {props.busy ? (
        <ActivityIndicator color={colors.accentText} />
      ) : (
        <Text style={[styles.text, { color: props.primary ? (off ? colors.muted : colors.accentText) : colors.text }]}>{props.label}</Text>
      )}
    </Pressable>
  );
}

const styles = StyleSheet.create({
  btn: {
    minHeight: 44,
    minWidth: 64,
    paddingHorizontal: 14,
    borderRadius: 8,
    borderWidth: 1,
    alignItems: "center",
    justifyContent: "center",
  },
  text: { fontFamily: MONO, fontSize: 14, fontWeight: "700" },
});
