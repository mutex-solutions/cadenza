/** A field for your own @name: the @ is there already, and under it why a name was not taken, with others to press on. */
import { useId } from "react";
import { StyleSheet, View } from "react-native";
import type { NameChoiceState } from "@cadenza/app-state";
import { MONO, useTheme } from "../../theme";
import { LinkButton } from "../../ui/LinkButton";
import { Message } from "../../ui/Message";
import { Text, TextInput } from "../../ui/Text";
import { useLargeText } from "../../ui/useLargeText";

export function NameField(props: {
  label: string;
  typed: string;
  refusal: Pick<NameChoiceState, "error" | "offer" | "names">;
  onType: (text: string) => void;
  onPick: (name: string) => void;
  onSubmit?: () => void;
  disabled?: boolean;
  /** What to type, while nothing is wrong. */
  hint?: string;
  /** On a tinted card its quiet words need the stronger grey. */
  inCard?: boolean;
}) {
  const { colors } = useTheme();
  const { error, offer, names } = props.refusal;
  const label = useId();
  const large = useLargeText();
  const quiet = { color: props.inCard ? colors.mutedOnFill : colors.muted };
  return (
    <View>
      <Text nativeID={label} style={[styles.label, quiet]}>
        {props.label}
      </Text>
      <View style={[styles.box, { borderColor: error ? colors.danger : colors.edge, backgroundColor: colors.surface }]}>
        <Text accessible={false} importantForAccessibility="no" style={[styles.text, { color: colors.mutedOnFill }]}>
          @
        </Text>
        <TextInput
          testID="name-field"
          accessibilityLabel={props.label}
          accessibilityLabelledBy={label}
          accessibilityHint={error || props.hint}
          value={props.typed}
          editable={!props.disabled}
          // Somebody types the @ too: it is not part of the name. Nor is a line break in something pasted.
          onChangeText={(t) => props.onType(t.replace(/^\s*@|[\r\n]/g, ""))}
          onSubmitEditing={props.onSubmit}
          // A long name wraps: scrolled to its end behind the @, it would read as another name.
          multiline
          scrollEnabled={false}
          submitBehavior="blurAndSubmit"
          returnKeyType="done"
          autoCapitalize="none"
          autoCorrect={false}
          autoComplete="off"
          spellCheck={false}
          style={[styles.text, styles.input, { color: colors.text }]}
        />
      </View>
      {error ? <Message kind="error">{error}</Message> : props.hint ? <Text style={[styles.hint, quiet]}>{props.hint}</Text> : null}
      {names.length ? (
        <View style={large ? null : styles.offers}>
          <Text style={[styles.offer, quiet]}>{offer}</Text>
          <View style={[styles.names, large ? null : styles.beside]}>
            {names.map((n) => (
              <LinkButton key={n} label={`@${n}`} onPress={() => props.onPick(n)} testID={`name-free-${n}`} />
            ))}
          </View>
        </View>
      ) : null}
    </View>
  );
}

const styles = StyleSheet.create({
  hint: { fontFamily: MONO, fontSize: 13, lineHeight: 19, marginTop: 6 },
  label: { fontFamily: MONO, fontSize: 13, marginBottom: 6 },
  box: { flexDirection: "row", alignItems: "flex-start", minHeight: 48, borderWidth: 1, borderRadius: 8, paddingLeft: 12 },
  // The @ and the name's first line stand at one height, however many lines follow.
  text: { fontFamily: MONO, fontSize: 15, lineHeight: 22, paddingVertical: 12 },
  input: { flex: 1, minWidth: 0, minHeight: 46, paddingLeft: 1, paddingRight: 12 },
  offers: { flexDirection: "row", columnGap: 12 },
  // On one line with the first name, which has 44 of height to press on.
  offer: { fontFamily: MONO, fontSize: 13, lineHeight: 19, marginTop: 12 },
  // Names that don't fit in one row stand under each other, not under the words before them.
  names: { flexDirection: "row", flexWrap: "wrap", columnGap: 14 },
  beside: { flex: 1 },
});
