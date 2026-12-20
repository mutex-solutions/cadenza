import { Pressable, StyleSheet, View } from "react-native";
import { Text } from "./Text";
import { MONO, useTheme } from "../theme";

/**
 * The mock's segmented control (`.seg`): equal segments on a quiet track, the
 * chosen one raised. Reads as tabs, each with its selected state. "round"
 * sizes it like the reading view's round tabs (`.rounds`): only as wide as
 * its labels, 30 pt segments.
 */
export function Segmented<T extends string>(props: {
  options: readonly { value: T; label: string }[];
  value: T;
  onChange: (v: T) => void;
  label: string;
  size?: "default" | "round";
  testID?: string;
  /** Where each segment sits in the track, for a scrolling parent to bring the chosen one into view. */
  onItemLayout?: (value: T, x: number, width: number) => void;
}) {
  const { colors } = useTheme();
  const round = props.size === "round";
  return (
    <View
      testID={props.testID}
      accessibilityRole="tablist"
      accessibilityLabel={props.label}
      style={[round ? styles.roundTrack : styles.track, { backgroundColor: colors.surface }]}
    >
      {props.options.map((o) => {
        const on = o.value === props.value;
        return (
          <Pressable
            key={o.value}
            accessibilityRole="tab"
            accessibilityState={{ selected: on }}
            onPress={() => props.onChange(o.value)}
            onLayout={
              props.onItemLayout ? (e) => props.onItemLayout?.(o.value, e.nativeEvent.layout.x, e.nativeEvent.layout.width) : undefined
            }
            style={[round ? styles.roundItem : styles.item, on && [styles.on, { backgroundColor: colors.segment }]]}
          >
            <Text numberOfLines={1} style={[round ? styles.roundText : styles.text, { color: on ? colors.text : colors.text2 }]}>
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
  item: { flex: 1, height: 34, borderRadius: 8, alignItems: "center", justifyContent: "center", paddingHorizontal: 6 },
  text: { fontFamily: MONO, fontSize: 14, fontWeight: "600" },
  roundTrack: { flexDirection: "row", alignSelf: "flex-start", borderRadius: 10, padding: 3 },
  roundItem: { height: 30, borderRadius: 7, paddingHorizontal: 14, alignItems: "center", justifyContent: "center" },
  roundText: { fontFamily: MONO, fontSize: 13, fontWeight: "600" },
  on: shadow,
});
