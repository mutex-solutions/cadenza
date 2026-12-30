/**
 * A field that takes several people: a box for each, by Return, a comma or a pasted list. What a person is, and what
 * they are chosen for, is up to the PeopleList it is given.
 */
import { useEffect, useRef, useSyncExternalStore, type ComponentRef } from "react";
import { AccessibilityInfo, Pressable, StyleSheet, useWindowDimensions, View } from "react-native";
import { fullLine, nameOn, peoplePlaceholder, type PeopleList, type Selected } from "@cadenza/app-state";
import { MONO, useTheme } from "../../theme";
import { Icon } from "../../ui/Icon";
import { Note } from "../../ui/Note";
import { Text, TextInput } from "../../ui/Text";
import { useLargeText } from "../../ui/useLargeText";

export function PeopleField({
  people,
  on,
  label,
  empty,
  onSubmit,
  onFocus,
}: {
  people: PeopleList;
  /** The server their @names are on, when it is another one. */
  on?: string;
  label: string;
  /** What the empty field says, when it isn't the usual. */
  empty?: string;
  onSubmit: () => void;
  onFocus?: () => void;
}) {
  const { colors } = useTheme();
  const { fontScale } = useWindowDimensions();
  const state = useSyncExternalStore(people.subscribe, people.getState);
  const input = useRef<ComponentRef<typeof TextInput>>(null);
  // Android tells a new cursor after the new text, iOS before it: the last two hold what a paste replaced.
  const selected = useRef<Selected[]>([]);
  const { said, typed, boxes, busy } = state;
  useEffect(() => {
    if (said) AccessibilityInfo.announceForAccessibility(said);
  }, [said]);
  const full = fullLine(state);
  const large = useLargeText();
  const change = (id: string) => {
    people.change(id);
    input.current?.focus();
  };
  return (
    <View>
      {/* In place of the placeholder with large text: a placeholder is cut, this wraps. */}
      {large ? (
        <Text style={[styles.hint, { color: colors.muted }]} accessibilityElementsHidden importantForAccessibility="no">
          {peoplePlaceholder({ ...state, boxes: [] }, empty)}
        </Text>
      ) : null}
      <View testID="people" style={[styles.box, { backgroundColor: colors.sheet, borderColor: colors.edge }]}>
        {boxes.map((b) => {
          const why = b.wrong ?? b.failed;
          return (
            <View
              key={b.id}
              testID="person"
              style={[
                styles.person,
                why ? [styles.all, { borderColor: colors.danger }] : { borderColor: colors.line, backgroundColor: colors.sheet },
              ]}
            >
              <Pressable
                style={[styles.name, why ? styles.grow : null]}
                disabled={!why || busy}
                onPress={() => change(b.id)}
                accessibilityRole={why ? "button" : "text"}
                accessibilityLabel={why ? `${b.name}, ${why}` : nameOn(b.name, on)}
                accessibilityHint={why ? "Puts it back in the field to change it" : undefined}
              >
                <Text style={[styles.text, { color: colors.text }]}>{why ? b.name : nameOn(b.name, on)}</Text>
                {why ? <Text style={[styles.why, { color: colors.danger }]}>{why}</Text> : null}
              </Pressable>
              <Pressable
                style={styles.x}
                hitSlop={4}
                disabled={busy}
                onPress={() => people.remove(b.id)}
                accessibilityRole="button"
                accessibilityLabel={`Remove ${b.name}`}
              >
                <Icon name="close" size={16 * fontScale} color={colors.text} />
              </Pressable>
            </View>
          );
        })}
        <TextInput
          ref={input}
          accessibilityLabel={label}
          value={typed}
          onChangeText={(text) => people.type(text, selected.current)}
          onSelectionChange={(e) => (selected.current = [e.nativeEvent.selection, ...selected.current].slice(0, 2))}
          onFocus={onFocus}
          onKeyPress={(e) => e.nativeEvent.key === "Backspace" && people.removeLast()}
          onSubmitEditing={() => (typed ? people.add() : onSubmit())}
          submitBehavior="submit"
          autoCapitalize="none"
          autoCorrect={false}
          keyboardType="email-address"
          placeholder={large ? undefined : peoplePlaceholder(state, empty)}
          placeholderTextColor={colors.muted}
          style={[styles.input, { color: colors.text }]}
          testID="share-to"
        />
      </View>
      {full ? <Note>{full}</Note> : null}
    </View>
  );
}

const styles = StyleSheet.create({
  all: { width: "100%" },
  box: { flexDirection: "row", flexWrap: "wrap", gap: 6, padding: 4, borderWidth: 1, borderRadius: 12 },
  person: { flexDirection: "row", alignItems: "center", maxWidth: "100%", borderWidth: 1, borderRadius: 10 },
  name: { flexShrink: 1, paddingLeft: 10, paddingVertical: 6 },
  // Only in the full-width box: a name that grows in a small box makes the field count a line for every box.
  grow: { flexGrow: 1 },
  hint: { fontFamily: MONO, fontSize: 13, lineHeight: 18, marginBottom: 6 },
  text: { fontFamily: MONO, fontSize: 14, lineHeight: 20 },
  why: { fontFamily: MONO, fontSize: 12.5, lineHeight: 18 },
  x: { minWidth: 36, minHeight: 36, paddingHorizontal: 6, alignItems: "center", justifyContent: "center" },
  input: { flexGrow: 1, flexBasis: 140, minWidth: 0, minHeight: 44, paddingHorizontal: 8, fontFamily: MONO, fontSize: 15 },
});

export const emptyField = { hint: styles.hint, box: styles.box, input: styles.input };
