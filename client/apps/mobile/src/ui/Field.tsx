import { useId } from "react";
import { StyleSheet, View, type TextInputProps } from "react-native";
import { Text, TextInput } from "./Text";
import { MONO, useTheme } from "../theme";
import { Message } from "./Message";

/** A labelled text input, with what's wrong with it, if anything, right under it. */
export function Field(props: TextInputProps & { label: string; error?: string }) {
  const { colors } = useTheme();
  const { label, error, style, ...rest } = props;
  const id = useId();
  return (
    <View style={styles.field}>
      <Text nativeID={id} style={[styles.label, { color: colors.muted }]}>
        {label}
      </Text>
      <TextInput
        accessibilityLabel={label}
        accessibilityLabelledBy={id}
        accessibilityHint={error || undefined}
        placeholderTextColor={colors.mutedOnFill}
        style={[
          styles.input,
          { color: colors.text, borderColor: error ? colors.danger : colors.line, backgroundColor: colors.surface },
          style,
        ]}
        {...rest}
      />
      {error ? <Message kind="error">{error}</Message> : null}
    </View>
  );
}

const styles = StyleSheet.create({
  field: { marginBottom: 12 },
  label: { fontFamily: MONO, fontSize: 13, marginBottom: 6 },
  input: { minHeight: 48, borderWidth: 1, borderRadius: 8, paddingHorizontal: 12, fontFamily: MONO, fontSize: 15 },
});
