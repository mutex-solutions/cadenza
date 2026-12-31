import { StyleSheet, View } from "react-native";
import { MONO, useTheme } from "../../theme";
import { Icon } from "../../ui/Icon";
import { Text } from "../../ui/Text";
import { useLargeText } from "../../ui/useLargeText";

/** What a key may be used for beyond one command, with a clock. share: of its time, from 0 to 1. */
export function KeyClock({ big, small, note, share }: { big: string; small?: string; note?: string; share?: number }) {
  const { colors } = useTheme();
  const large = useLargeText();
  return (
    <>
      <View style={[styles.what, large && styles.under]} accessible>
        <Icon name="clock" size={28} color={colors.accentInk} />
        <View style={!large && styles.fill}>
          <Text style={[styles.big, { color: colors.text }]}>{big}</Text>
          {small ? <Text style={[styles.small, { color: colors.text }]}>{small}</Text> : null}
          {note ? <Text style={[styles.small, { color: colors.text2 }]}>{note}</Text> : null}
        </View>
      </View>
      {share === undefined ? null : <Meter share={share} />}
    </>
  );
}

/** Its words stand beside it, so a screen reader skips the bar. Never empty while there is time. */
export function Meter({ share }: { share: number }) {
  const { colors } = useTheme();
  return (
    <View
      style={[styles.meter, { backgroundColor: colors.surface }]}
      accessibilityElementsHidden
      importantForAccessibility="no-hide-descendants"
    >
      <View testID="meter" style={[styles.bar, { backgroundColor: colors.accent, width: `${Math.max(1, Math.round(share * 100))}%` }]} />
    </View>
  );
}

const styles = StyleSheet.create({
  what: { flexDirection: "row", alignItems: "center", gap: 12 },
  under: { flexDirection: "column", alignItems: "flex-start", gap: 4 },
  fill: { flex: 1 },
  big: { fontFamily: MONO, fontSize: 19, lineHeight: 26, fontWeight: "700" },
  small: { fontFamily: MONO, fontSize: 14, lineHeight: 21 },
  meter: { height: 6, borderRadius: 3, overflow: "hidden" },
  bar: { height: 6, borderRadius: 3 },
});
