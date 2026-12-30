/**
 * The fields of a card. They are real sign-in fields, so that a password manager can be searched for the entry: only
 * autoComplete says what each is for, and a key or anything else is left out of what the phone fills and learns.
 */
import { useId, useRef, type ComponentProps, type ComponentRef } from "react";
import { Platform, StyleSheet, View, type TextInput as NativeInput } from "react-native";
import type { AskedField } from "@cadenza/app-state/keys/parts";
import { MONO, useTheme } from "../../theme";
import { Message } from "../../ui/Message";
import { Text, TextInput } from "../../ui/Text";

type Input = ComponentProps<typeof TextInput>;

const FILLED: Record<
  AskedField["kind"],
  Pick<Input, "autoComplete" | "importantForAutofill" | "inputMode" | "keyboardType" | "secureTextEntry">
> = {
  // An Android keyboard writes down what is typed, to learn from it, but not in a field of this type. iOS doesn't know it.
  username: { autoComplete: "username", importantForAutofill: "yes", keyboardType: "visible-password" },
  password: { autoComplete: "current-password", importantForAutofill: "yes", secureTextEntry: true },
  otp: { autoComplete: "one-time-code", importantForAutofill: "yes" },
  token: { autoComplete: "off", importantForAutofill: "no", secureTextEntry: true },
  other: { autoComplete: "off", importantForAutofill: "no", secureTextEntry: true },
  // A passkey is never typed: its card has no field.
  passkey: { autoComplete: "off", importantForAutofill: "no" },
};
/** The numbers of an Android keyboard are a plain field. There a code from a message is offered in this type as well. */
const codeKeys = () => (Platform.OS === "ios" ? ({ inputMode: "numeric" } as const) : ({ keyboardType: "visible-password" } as const));
/** The phone needs to know the kind only while a field is empty. Then nothing of it is offered to be kept. */
const KEPT_OUT = { autoComplete: "off", importantForAutofill: "no" } as const;

/** One field: its label, what the agent calls it, what to know while one types, the variable it goes into, what was typed and what is wrong with that. */
export interface CardField {
  label: string;
  called?: string;
  kind: AskedField["kind"];
  hint?: string;
  into?: string;
  typed: string;
  error?: string;
}

/** onLast: every field has what it needs, and the person is done with the last one. */
export function KeyFields(props: {
  fields: readonly CardField[];
  disabled?: boolean;
  onType: (index: number, text: string) => void;
  onLast?: () => void;
}) {
  const inputs = useRef<(ComponentRef<typeof NativeInput> | null)[]>([]);
  /** The keyboard's own button gives nothing: it goes on, and from the last field to the first that misses something. */
  const onward = (from: number) => {
    const missing = props.fields.findIndex((field) => !field.typed || field.error);
    const next = inputs.current[from + 1] ?? inputs.current[missing];
    if (next) return next.focus();
    inputs.current[from]?.blur();
    props.onLast?.();
  };
  return (
    <View style={styles.fields}>
      {props.fields.map((field, i) => (
        <OneField
          key={i}
          field={field}
          disabled={props.disabled}
          onType={(text) => props.onType(i, text)}
          onNext={() => onward(i)}
          hold={(input) => (inputs.current[i] = input)}
        />
      ))}
    </View>
  );
}

function OneField(props: {
  field: CardField;
  disabled?: boolean;
  onType: (text: string) => void;
  onNext: () => void;
  hold: (input: ComponentRef<typeof NativeInput> | null) => void;
}) {
  const { colors } = useTheme();
  const own = useId();
  const { label, called, kind, hint, into, typed, error } = props.field;
  return (
    <View>
      <View style={styles.names}>
        <Text nativeID={own} style={[styles.label, { color: colors.muted }]}>
          {label}
          {called ? <Text style={[styles.called, { color: colors.text2 }]}>{` ${called}`}</Text> : null}
        </Text>
        {into ? <Text style={[styles.into, { color: colors.text2 }]}>{`$${into}`}</Text> : null}
      </View>
      <TextInput
        ref={props.hold}
        accessibilityLabel={[label, called, into && `$${into}`].filter(Boolean).join(", ")}
        accessibilityLabelledBy={own}
        accessibilityHint={error ?? hint}
        value={typed}
        onChangeText={props.onType}
        editable={!props.disabled}
        autoCapitalize="none"
        autoCorrect={false}
        spellCheck={false}
        returnKeyType="next"
        submitBehavior="submit"
        onSubmitEditing={props.onNext}
        {...FILLED[kind]}
        {...(kind === "otp" ? codeKeys() : {})}
        {...(typed ? KEPT_OUT : {})}
        style={[
          styles.input,
          kind === "otp" && styles.code,
          { color: colors.text, borderColor: error ? colors.danger : colors.edge, backgroundColor: colors.surface },
        ]}
      />
      {hint ? <Text style={[styles.hint, { color: colors.text2 }]}>{hint}</Text> : null}
      {error ? <Message kind="error">{error}</Message> : null}
    </View>
  );
}

const styles = StyleSheet.create({
  fields: { gap: 12 },
  names: { flexDirection: "row", flexWrap: "wrap", justifyContent: "space-between", columnGap: 12, marginBottom: 4 },
  label: { fontFamily: MONO, fontSize: 13, lineHeight: 19 },
  called: { fontFamily: MONO, fontSize: 12, lineHeight: 19 },
  into: { fontFamily: MONO, fontSize: 13, lineHeight: 19, fontWeight: "500" },
  input: { fontFamily: MONO, fontSize: 16, minHeight: 50, borderWidth: 1, borderRadius: 12, paddingHorizontal: 14 },
  hint: { fontFamily: MONO, fontSize: 14, lineHeight: 21, marginTop: 6 },
  code: { fontSize: 20, letterSpacing: 4 },
});
