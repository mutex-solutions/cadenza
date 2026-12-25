import { Pressable, StyleSheet, useWindowDimensions, View } from "react-native";
import { Text } from "./Text";
import { MONO, useTheme } from "../theme";

/** One choice of a swatch picker: its id, name and colour strip. */
export interface Swatch<T extends string> {
  id: T;
  name: string;
  colors: readonly string[];
}

/**
 * A grid of tiles for Style and Colours: each a strip of its colours over its name, the chosen one ringed. Its heading
 * names it: a name on the grid too would make a screen reader say it twice.
 */
export function SwatchPicker<T extends string>(props: {
  options: readonly Swatch<T>[];
  value: T | null;
  onChange: (id: T) => void;
  /** Smallest tile width in pt at the normal text size; 104 when not given. */
  minWidth?: number;
  testID?: string;
}) {
  const { colors } = useTheme();
  const { fontScale } = useWindowDimensions();
  return (
    <View testID={props.testID} style={styles.grid}>
      {props.options.map((o) => {
        const on = o.id === props.value;
        return (
          <Pressable
            key={o.id}
            testID={props.testID ? `${props.testID}-${o.id}` : undefined}
            accessibilityRole="button"
            accessibilityLabel={o.name}
            accessibilityState={{ selected: on }}
            onPress={() => props.onChange(o.id)}
            style={({ pressed }) => [
              styles.tile,
              { flexBasis: (props.minWidth ?? 104) * fontScale },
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
  tile: { flexGrow: 1, borderRadius: 12, gap: 6 },
  strip: { flexDirection: "row", height: 26, borderRadius: 7, overflow: "hidden", borderWidth: StyleSheet.hairlineWidth },
  cell: { flex: 1 },
  name: { fontFamily: MONO, fontSize: 13, fontWeight: "600" },
});
