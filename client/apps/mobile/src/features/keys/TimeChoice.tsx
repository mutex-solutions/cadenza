import { Pressable, StyleSheet, View } from "react-native";
import type { Duration } from "@cadenza/key-card";
import { MONO, useTheme } from "../../theme";
import { Text } from "../../ui/Text";
import { useLargeText } from "../../ui/useLargeText";

/** How long a key may be used, with the time the agent asked for marked. */
export function TimeChoice(props: {
  label: string;
  options: readonly { value: Duration; label: string }[];
  value: Duration;
  asked: Duration;
  askedLabel: string;
  disabled?: boolean;
  onPick: (value: Duration) => void;
}) {
  const { colors } = useTheme();
  const large = useLargeText();
  return (
    <View accessibilityRole="radiogroup" accessibilityLabel={props.label} style={[styles.track, { backgroundColor: colors.surface }]}>
      {props.options.map(({ value, label }) => {
        const [on, asked] = [value === props.value, value === props.asked];
        return (
          <Pressable
            key={value}
            accessibilityRole="radio"
            accessibilityLabel={asked ? `${label}, ${props.askedLabel}` : label}
            accessibilityState={{ checked: on, disabled: !!props.disabled }}
            disabled={props.disabled}
            onPress={() => props.onPick(value)}
            style={[
              styles.item,
              large && styles.half,
              { borderColor: on ? colors.edge : "transparent" },
              on && { backgroundColor: colors.segment },
            ]}
          >
            <Text style={[styles.text, { color: on ? colors.text : colors.text2 }]}>{label}</Text>
            {asked ? <Text style={[styles.asked, { color: colors.text }]}>{props.askedLabel}</Text> : null}
          </Pressable>
        );
      })}
    </View>
  );
}

const styles = StyleSheet.create({
  track: { flexDirection: "row", flexWrap: "wrap", borderRadius: 11, padding: 3 },
  item: {
    flexGrow: 1,
    borderWidth: 1,
    borderRadius: 8,
    minHeight: 44,
    paddingHorizontal: 5,
    alignItems: "center",
    justifyContent: "center",
  },
  half: { flexBasis: "40%" },
  text: { fontFamily: MONO, fontSize: 14, lineHeight: 18, fontWeight: "600", textAlign: "center" },
  asked: { fontFamily: MONO, fontSize: 12, lineHeight: 15 },
});
