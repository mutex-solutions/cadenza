import { Pressable, StyleSheet } from "react-native";
import { MONO, useTheme } from "../../theme";
import { Text } from "../../ui/Text";

/** Shown while a tap in the post picks the part to comment on; a tap here stops that. */
export function PickingBar({ onCancel }: { onCancel: () => void }) {
  const { colors } = useTheme();
  return (
    <Pressable
      testID="picking"
      accessibilityRole="button"
      accessibilityLabel="Tap the part to comment on. Tap here to stop."
      onPress={onCancel}
      style={[styles.bar, { backgroundColor: colors.accentSoft }]}
    >
      <Text style={[styles.note, { color: colors.accentInk }]}>Tap the part you want to comment on · Cancel</Text>
    </Pressable>
  );
}

const styles = StyleSheet.create({
  bar: { marginHorizontal: 16, borderRadius: 12 },
  note: { fontFamily: MONO, fontSize: 14, padding: 16 },
});
