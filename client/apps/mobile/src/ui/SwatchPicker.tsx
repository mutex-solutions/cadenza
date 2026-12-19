import { Pressable, StyleSheet, View } from "react-native";
import { Text } from "./Text";
import { MONO, useTheme } from "../theme";

/** One choice of a swatch picker: its id, name and colour strip. */
export interface Swatch<T extends string> {
  id: T;
  name: string;
  colors: readonly string[];
}

/**
 * The mock's `.skins` grid (Style, Colours): each choice a tile with a strip
 * of its colours over its name; the chosen one ringed in the accent.
 */
export function SwatchPicker<T extends string>(props: {
  label: string;
  options: readonly Swatch<T>[];
  value: T | null;
  onChange: (id: T) => void;
  /** Smallest tile width: the mock's 6.5rem for styles, 8.25rem for colours. */
  minWidth?: number;
  testID?: string;
}) {
  const { colors } = useTheme();
  return (
    <View testID={props.testID} accessibilityLabel={props.label} style={styles.grid}>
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
              { flexBasis: props.minWidth ?? 104 },
              { backgroundColor: colors.sheet, borderColor: on ? colors.accent : colors.line, borderWidth: on ? 2 : 1 },
              { padding: on ? 7 : 8, transform: [{ scale: pressed ? 0.97 : 1 }] },
            ]}
          >
            <View style={[styles.strip, { borderColor: colors.line }]}>
              {o.colors.map((c, i) => (
                <View key={i} style={[styles.cell, { backgroundColor: c }]} />
              ))}
            </View>
            <Text numberOfLines={1} style={[styles.name, { color: colors.text }]}>
              {o.name}
            </Text>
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
