import { useId, type ComponentProps } from "react";
import { StyleSheet, View } from "react-native";
import { Text, TextInput } from "./Text";
import { MONO, useTheme } from "../theme";
import { Message } from "./Message";

/** A labelled text input, with what's wrong with it, if anything, right under it. */
export function Field(
  props: ComponentProps<typeof TextInput> & {
    label: string;
    error?: string;
    /** The nativeID of a text that shows the label already, such as the sheet's title: none is drawn above the input. */
    titleId?: string;
    /** On a card, which is tinted and spaces its parts itself. */
    inCard?: boolean;
  },
) {
  const { colors } = useTheme();
  const { label, error, titleId, inCard, style, ...rest } = props;
  const own = useId();
  return (
    <View style={inCard ? undefined : styles.field}>
      {titleId ? null : (
        <Text nativeID={own} accessibilityElementsHidden style={[styles.label, { color: inCard ? colors.mutedOnFill : colors.muted }]}>
          {label}
        </Text>
      )}
      <TextInput
        accessibilityLabel={label}
        accessibilityLabelledBy={titleId ?? own}
        accessibilityHint={error || undefined}
        placeholderTextColor={colors.mutedOnFill}
        style={[
          fieldStyles.input,
          { color: colors.text, borderColor: error ? colors.danger : colors.edge, backgroundColor: colors.surface },
          style,
        ]}
        {...rest}
      />
      {error ? <Message kind="error">{error}</Message> : null}
    </View>
  );
}

/** How the input looks: what is measured in its place has to break its lines where it does. */
export const fieldStyles = StyleSheet.create({
  input: { minHeight: 48, borderWidth: 1, borderRadius: 8, paddingHorizontal: 12, fontFamily: MONO, fontSize: 15 },
});

const styles = StyleSheet.create({
  field: { marginBottom: 12 },
  label: { fontFamily: MONO, fontSize: 13, marginBottom: 6 },
});
