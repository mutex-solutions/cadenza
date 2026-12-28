import { Pressable, StyleSheet, View } from "react-native";
import { Text } from "./Text";
import { MONO, useTheme } from "../theme";
import { useTextScale } from "./useLargeText";

/** One choice of a swatch picker: its id, name and colour strip. */
export interface Swatch<T extends string> {
  id: T;
  name: string;
  colors: readonly string[];
}

/**
 * A grid of tiles for Style: each a strip of its colours over its name, the chosen one ringed. Its heading names it: a
 * name on the grid too would make a screen reader say it twice.
 */
export function SwatchPicker<T extends string>(props: {
  options: readonly Swatch<T>[];
  value: T | null;
  onChange: (id: T) => void;
  testID?: string;
}) {
  const { colors } = useTheme();
  const scale = useTextScale();
  return (
    <View testID={props.testID} style={styles.grid}>
      {props.options.map((o) => {
        const on = o.id === props.value;
        return (
          <Pressable
            key={o.id}
            testID={props.testID ? `${props.testID}-${o.id}` : undefined}
            accessibilityRole="radio"
            accessibilityLabel={o.name}
            accessibilityState={{ checked: on }}
            onPress={() => props.onChange(o.id)}
            style={({ pressed }) => [
              styles.tile,
              { flexBasis: 96 * scale },
              { backgroundColor: colors.sheet, borderColor: on ? colors.accent : colors.line, borderWidth: on ? 2 : 1 },
              { padding: on ? 7 : 8, transform: [{ scale: pressed ? 0.97 : 1 }] },
            ]}
          >
            <View style={[styles.strip, { borderColor: colors.line }]}>
              {o.colors.map((c, i) => (
                <View key={i} style={[styles.cell, { backgroundColor: c }]} />
              ))}
            </View>
            <Text style={[styles.name, { color: colors.text }]}>{o.name}</Text>
          </Pressable>
        );
      })}
    </View>
  );
}

const styles = StyleSheet.create({
  grid: { flexDirection: "row", flexWrap: "wrap", gap: 8 },
  tile: { flexGrow: 1, minHeight: 80, borderRadius: 12, gap: 6 },
  strip: { flexDirection: "row", height: 14, borderRadius: 4, overflow: "hidden", borderWidth: StyleSheet.hairlineWidth },
  cell: { flex: 1 },
  name: { fontFamily: MONO, fontSize: 13, lineHeight: 19 },
});
