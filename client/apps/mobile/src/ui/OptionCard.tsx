import { ActivityIndicator, Pressable, StyleSheet, Text, View } from "react-native";
import { MONO, useTheme } from "../theme";

/**
 * A large choice on a card: an icon tile, a title and one line under it, and
 * a chevron (or a spinner while it works). The Welcome's options and the
 * servers found on the network use it.
 */
export function OptionCard(props: {
  title: string;
  hint: string;
  onPress: () => void;
  /** A glyph in the icon tile; none leaves the tile out. */
  glyph?: string;
  /** A short tag beside the title, e.g. Local or Public. */
  badge?: string;
  busy?: boolean;
  disabled?: boolean;
  testID?: string;
}) {
  const { colors } = useTheme();
  const off = props.disabled || props.busy;
  const label = [props.title, props.badge, props.hint].filter(Boolean).join(", ");
  return (
    <Pressable
      testID={props.testID}
      accessibilityRole="button"
      accessibilityLabel={label}
      accessibilityState={{ disabled: !!off, busy: !!props.busy }}
      disabled={off}
      onPress={props.onPress}
      style={({ pressed }) => [
        styles.card,
        { borderColor: colors.line, backgroundColor: pressed ? colors.surface : colors.sheet, opacity: props.disabled ? 0.5 : 1 },
      ]}
    >
      {props.glyph ? (
        <View style={[styles.tile, { backgroundColor: colors.accentSoft }]} importantForAccessibility="no-hide-descendants">
          <Text style={[styles.glyph, { color: colors.accentInk }]}>{props.glyph}</Text>
        </View>
      ) : null}
      <View style={styles.text}>
        <View style={styles.top}>
          <Text style={[styles.title, { color: colors.text }]}>{props.title}</Text>
          {props.badge ? <Text style={[styles.badge, { color: colors.muted, borderColor: colors.line }]}>{props.badge}</Text> : null}
        </View>
        <Text style={[styles.hint, { color: colors.muted }]}>{props.hint}</Text>
      </View>
      {props.busy ? (
        <ActivityIndicator color={colors.muted} />
      ) : (
        <Text style={[styles.chev, { color: colors.lineStrong }]} importantForAccessibility="no">
          ›
        </Text>
      )}
    </Pressable>
  );
}

const styles = StyleSheet.create({
  card: { flexDirection: "row", alignItems: "center", gap: 12, minHeight: 64, borderWidth: 1, borderRadius: 8, padding: 12 },
  tile: { width: 44, height: 44, borderRadius: 8, alignItems: "center", justifyContent: "center" },
  glyph: { fontFamily: MONO, fontSize: 20, fontWeight: "700" },
  text: { flex: 1, gap: 2 },
  top: { flexDirection: "row", alignItems: "center", gap: 8 },
  title: { fontFamily: MONO, fontSize: 15, fontWeight: "700", flexShrink: 1 },
  badge: { fontFamily: MONO, fontSize: 11, borderWidth: 1, borderRadius: 4, paddingHorizontal: 6, paddingVertical: 1 },
  hint: { fontFamily: MONO, fontSize: 12, lineHeight: 17 },
  chev: { fontFamily: MONO, fontSize: 22 },
});
