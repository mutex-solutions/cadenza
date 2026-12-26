import { Pressable, StyleSheet, View } from "react-native";
import type { HostQuestion } from "../../../lib/hostQuestions";
import { MONO, useTheme } from "../../../theme";
import { Text } from "../../../ui/Text";

/** The answers to pick from, as radios. What the agent recommends says so and is never picked for you. */
export function Choices(props: { choices: HostQuestion["choices"]; disabled?: boolean; onChoose: (index: number) => void }) {
  const { colors } = useTheme();
  if (!props.choices.length) return null;
  return (
    <View style={styles.choices} accessibilityRole="radiogroup">
      {props.choices.map((c, i) => (
        <Pressable
          key={c.text}
          accessibilityRole="radio"
          accessibilityLabel={`${i + 1}. ${c.text}${c.tag ? `, ${c.tag}` : ""}`}
          accessibilityState={{ checked: c.on, disabled: !!props.disabled }}
          disabled={props.disabled}
          onPress={() => props.onChoose(i)}
          style={({ pressed }) => [
            styles.choice,
            { backgroundColor: colors.sheet, borderColor: c.on ? colors.accent : colors.line, borderWidth: c.on ? 2 : 1 },
            c.on && styles.on,
            { transform: [{ scale: pressed ? 0.985 : 1 }] },
          ]}
        >
          <View testID="choice-ring" style={[styles.rad, { borderColor: c.on ? colors.accent : colors.muted }]}>
            {c.on ? <View style={[styles.dot, { backgroundColor: colors.accent }]} /> : null}
          </View>
          <View style={styles.label}>
            <Text style={[styles.text, { color: colors.text }]}>{c.text}</Text>
            {c.tag ? <Text style={[styles.tag, { color: colors.text2 }]}>{c.tag}</Text> : null}
          </View>
        </Pressable>
      ))}
    </View>
  );
}

const styles = StyleSheet.create({
  choices: { gap: 8 },
  choice: {
    flexDirection: "row",
    alignItems: "center",
    gap: 12,
    minHeight: 50,
    borderRadius: 12,
    paddingVertical: 12,
    paddingHorizontal: 14,
  },
  on: { paddingVertical: 11, paddingHorizontal: 13 },
  rad: { width: 20, height: 20, borderRadius: 10, borderWidth: 1.5, alignItems: "center", justifyContent: "center" },
  dot: { width: 10, height: 10, borderRadius: 5 },
  label: { flexShrink: 1 },
  text: { fontFamily: MONO, fontSize: 16, fontWeight: "500" },
  tag: { fontFamily: MONO, fontSize: 12.5, lineHeight: 18 },
});
