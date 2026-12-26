import { Pressable, StyleSheet, View } from "react-native";
import { Text } from "./Text";
import { MONO, useTheme } from "../theme";
import { useLargeText } from "./useLargeText";

/**
 * A segmented control, read as tabs. "round" sizes it like the reading view's
 * round tabs: only as wide as its labels.
 */
export function Segmented<T extends string>(props: {
  options: readonly { value: T; label: string }[];
  value: T;
  onChange: (v: T) => void;
  label: string;
  disabled?: boolean;
  size?: "default" | "round";
  testID?: string;
  /** Where each segment sits in the track, for a scrolling parent to bring the chosen one into view. */
  onItemLayout?: (value: T, x: number, width: number) => void;
}) {
  const { colors } = useTheme();
  const round = props.size === "round";
  // With large text a word would break in the middle: more than three stand two by two.
  const pairs = useLargeText() && !round && props.options.length > 3;
  return (
    <View
      testID={props.testID}
      accessibilityRole="tablist"
      accessibilityLabel={props.label}
      style={[round ? styles.roundTrack : styles.track, pairs && styles.pairs, { backgroundColor: colors.surface }]}
    >
      {props.options.map((o) => {
        const on = o.value === props.value;
        return (
          <Pressable
            key={o.value}
            accessibilityRole="tab"
            accessibilityState={props.disabled ? { selected: on, disabled: true } : { selected: on }}
            disabled={props.disabled}
            onPress={() => props.onChange(o.value)}
            onLayout={
              props.onItemLayout ? (e) => props.onItemLayout?.(o.value, e.nativeEvent.layout.x, e.nativeEvent.layout.width) : undefined
            }
            style={[round ? styles.roundItem : styles.item, pairs && styles.half, on && [styles.on, { backgroundColor: colors.segment }]]}
          >
            <Text
              numberOfLines={round ? 1 : undefined}
              style={[round ? styles.roundText : styles.text, { color: on ? colors.text : props.disabled ? colors.muted : colors.text2 }]}
            >
              {o.label}
            </Text>
          </Pressable>
        );
      })}
    </View>
  );
}

const shadow = { shadowColor: "#000", shadowOpacity: 0.1, shadowRadius: 1.5, shadowOffset: { width: 0, height: 1 }, elevation: 1 };

const styles = StyleSheet.create({
  track: { flexDirection: "row", borderRadius: 11, padding: 3 },
  item: { flex: 1, minHeight: 42, borderRadius: 8, alignItems: "center", justifyContent: "center", paddingHorizontal: 6 },
  pairs: { flexWrap: "wrap" },
  half: { flexBasis: "40%" },
  text: { fontFamily: MONO, fontSize: 14, fontWeight: "600", textAlign: "center" },
  roundTrack: { flexDirection: "row", alignSelf: "flex-start", borderRadius: 10, padding: 3 },
  roundItem: { minHeight: 30, borderRadius: 7, paddingHorizontal: 14, alignItems: "center", justifyContent: "center" },
  roundText: { fontFamily: MONO, fontSize: 13, fontWeight: "600" },
  on: shadow,
});
