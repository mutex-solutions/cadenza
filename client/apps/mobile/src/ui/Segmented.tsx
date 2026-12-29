import { Pressable, StyleSheet, View } from "react-native";
import { Text } from "./Text";
import { MONO, useTheme } from "../theme";
import { readRole } from "./readRole";
import { useLargeText } from "./useLargeText";

/** Letters of a word that a third of a phone's width holds at twice the size. */
const THIRD_FITS = 6;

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
  /** With large text each stands under the other. */
  stack?: boolean;
  testID?: string;
  /** Where each segment sits in the track, for a scrolling parent to bring the chosen one into view. */
  onItemLayout?: (value: T, x: number, width: number) => void;
}) {
  const { colors, scheme } = useTheme();
  // In the dark the two fills are close, and no shadow tells them apart.
  const ring = scheme === "dark" ? colors.edge : "transparent";
  const round = props.size === "round";
  // With large text a word would break in the middle: more than three stand two by two, and so do three with a long word.
  const long = props.options.some((o) => o.label.split(" ").some((word) => word.length > THIRD_FITS));
  const large = useLargeText();
  const column = large && !!props.stack;
  const pairs = large && !column && !round && (props.options.length > 3 || (props.options.length === 3 && long));
  return (
    <View
      testID={props.testID}
      accessibilityRole="tablist"
      accessibilityLabel={props.label}
      style={[
        round ? styles.roundTrack : styles.track,
        pairs && styles.pairs,
        column && styles.column,
        { backgroundColor: colors.surface },
      ]}
    >
      {props.options.map((o) => {
        const on = o.value === props.value;
        return (
          <Pressable
            key={o.value}
            accessibilityRole={readRole("tab")}
            accessibilityState={props.disabled ? { selected: on, disabled: true } : { selected: on }}
            disabled={props.disabled}
            onPress={() => props.onChange(o.value)}
            onLayout={
              props.onItemLayout ? (e) => props.onItemLayout?.(o.value, e.nativeEvent.layout.x, e.nativeEvent.layout.width) : undefined
            }
            style={[
              round ? styles.roundItem : styles.item,
              pairs && styles.half,
              column && styles.whole,
              on && [styles.on, { backgroundColor: colors.segment, borderColor: ring }],
            ]}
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
  item: {
    flex: 1,
    borderWidth: 1,
    borderColor: "transparent",
    minHeight: 42,
    borderRadius: 8,
    alignItems: "center",
    justifyContent: "center",
    paddingHorizontal: 5,
  },
  pairs: { flexWrap: "wrap" },
  column: { flexDirection: "column" },
  half: { flexBasis: "40%" },
  whole: { flex: 0, minHeight: 44 },
  text: { fontFamily: MONO, fontSize: 14, fontWeight: "600", textAlign: "center" },
  roundTrack: { flexDirection: "row", alignSelf: "flex-start", borderRadius: 10, padding: 3 },
  roundItem: {
    borderWidth: 1,
    borderColor: "transparent",
    minHeight: 30,
    borderRadius: 7,
    paddingHorizontal: 13,
    alignItems: "center",
    justifyContent: "center",
  },
  roundText: { fontFamily: MONO, fontSize: 13, fontWeight: "600" },
  on: shadow,
});
