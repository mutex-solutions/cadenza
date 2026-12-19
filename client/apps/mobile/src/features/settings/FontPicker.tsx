import { Pressable, StyleSheet, View } from "react-native";
import { Text } from "../../ui/Text";
import { FONT_PAIRS, type FontPairId } from "@cadenza/tokens";
import { FONT_FAMILIES } from "../../lib/monoFont";
import { MONO, useTheme } from "../../theme";

/**
 * Settings → Font under Terminal (the mock's `.skins.fonts`): each pair as a
 * tile showing "ls ~/art" in its mono and "Sans for reading" in its sans,
 * with the pair's name and note. A new pick restarts the app to apply it.
 */
export function FontPicker(props: { value: FontPairId; onChange: (id: FontPairId) => void }) {
  const { colors } = useTheme();
  return (
    <View accessibilityLabel="Font" style={styles.grid}>
      {FONT_PAIRS.map((p) => {
        const on = p.id === props.value;
        const f = FONT_FAMILIES[p.id];
        return (
          <Pressable
            key={p.id}
            testID={`font-${p.id}`}
            accessibilityRole="button"
            accessibilityLabel={p.name}
            accessibilityHint={p.note}
            accessibilityState={{ selected: on }}
            onPress={() => !on && props.onChange(p.id)}
            style={[
              styles.tile,
              {
                backgroundColor: colors.sheet,
                borderColor: on ? colors.accent : colors.line,
                borderWidth: on ? 2 : 1,
                padding: on ? 9 : 10,
              },
            ]}
          >
            <Text style={[styles.spec, { color: colors.text, fontFamily: f.mono }]}>ls ~/art</Text>
            <Text style={[styles.prose, { color: colors.text2, fontFamily: f.sans }]}>Sans for reading</Text>
            <Text style={[styles.name, { color: colors.text }]}>{p.name}</Text>
            <Text style={[styles.note, { color: colors.muted }]}>{p.note}</Text>
          </Pressable>
        );
      })}
    </View>
  );
}

const styles = StyleSheet.create({
  grid: { flexDirection: "row", flexWrap: "wrap", gap: 8 },
  tile: { flexGrow: 1, flexBasis: 190, borderRadius: 12, gap: 4 },
  spec: { fontSize: 15, lineHeight: 20 },
  prose: { fontSize: 13, lineHeight: 18 },
  name: { fontFamily: MONO, fontSize: 13, fontWeight: "600", marginTop: 4 },
  note: { fontFamily: MONO, fontSize: 12, lineHeight: 16 },
});
