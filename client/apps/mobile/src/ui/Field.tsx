import { StyleSheet, Text, TextInput, View, type TextInputProps } from "react-native";
import { MONO, useTheme } from "../theme";

/** A labelled text input. */
export function Field(props: TextInputProps & { label: string }) {
  const { colors } = useTheme();
  const { label, style, ...rest } = props;
  return (
    <View style={styles.field}>
      <Text style={[styles.label, { color: colors.muted }]}>{label}</Text>
      <TextInput
        accessibilityLabel={label}
        placeholderTextColor={colors.muted}
        style={[styles.input, { color: colors.text, borderColor: colors.line, backgroundColor: colors.surface }, style]}
        {...rest}
      />
    </View>
  );
}

const styles = StyleSheet.create({
  field: { marginBottom: 12 },
  label: { fontFamily: MONO, fontSize: 13, marginBottom: 6 },
  input: { minHeight: 48, borderWidth: 1, borderRadius: 8, paddingHorizontal: 12, fontFamily: MONO, fontSize: 15 },
});
