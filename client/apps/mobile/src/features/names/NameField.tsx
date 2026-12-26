/** A field for your own @name: the @ is there already, and under it why a name was not taken, with others to press on. */
import { useId } from "react";
import { StyleSheet, View } from "react-native";
import type { NameChoiceState } from "@cadenza/app-state";
import { MONO, useTheme } from "../../theme";
import { LinkButton } from "../../ui/LinkButton";
import { Message } from "../../ui/Message";
import { Text, TextInput } from "../../ui/Text";

export function NameField(props: {
  label: string;
  typed: string;
  refusal: Pick<NameChoiceState, "error" | "offer" | "names">;
  onType: (text: string) => void;
  onPick: (name: string) => void;
  onSubmit?: () => void;
  disabled?: boolean;
  /** On a tinted card its quiet words need the stronger grey. */
  inCard?: boolean;
}) {
  const { colors } = useTheme();
  const { error, offer, names } = props.refusal;
  const label = useId();
  const quiet = { color: props.inCard ? colors.mutedOnFill : colors.muted };
  return (
    <View>
      <Text nativeID={label} style={[styles.label, quiet]}>
        {props.label}
      </Text>
      <View style={[styles.box, { borderColor: error ? colors.danger : colors.line, backgroundColor: colors.surface }]}>
        <Text accessible={false} importantForAccessibility="no" style={[styles.text, { color: colors.mutedOnFill }]}>
          @
        </Text>
        <TextInput
          testID="name-field"
          accessibilityLabel={props.label}
          accessibilityLabelledBy={label}
          accessibilityHint={error || undefined}
          value={props.typed}
          editable={!props.disabled}
          // Somebody types the @ too: it is not part of the name.
          onChangeText={(t) => props.onType(t.replace(/^\s*@/, ""))}
          onSubmitEditing={props.onSubmit}
          returnKeyType="done"
          autoCapitalize="none"
          autoCorrect={false}
          autoComplete="off"
          spellCheck={false}
          style={[styles.text, styles.input, { color: colors.text }]}
        />
      </View>
      {error ? <Message kind="error">{error}</Message> : null}
      {names.length ? (
        <View style={styles.names}>
          <Text style={[styles.offer, quiet]}>{offer}</Text>
          {names.map((n) => (
            <LinkButton key={n} label={`@${n}`} onPress={() => props.onPick(n)} testID={`name-free-${n}`} />
          ))}
        </View>
      ) : null}
    </View>
  );
}

const styles = StyleSheet.create({
  label: { fontFamily: MONO, fontSize: 13, marginBottom: 6 },
  box: { flexDirection: "row", alignItems: "center", minHeight: 48, borderWidth: 1, borderRadius: 8, paddingLeft: 12 },
  text: { fontFamily: MONO, fontSize: 15 },
  input: { flex: 1, minWidth: 0, minHeight: 46, paddingLeft: 1, paddingRight: 12 },
  names: { flexDirection: "row", flexWrap: "wrap", alignItems: "center", columnGap: 14 },
  offer: { fontFamily: MONO, fontSize: 13, lineHeight: 19 },
});
