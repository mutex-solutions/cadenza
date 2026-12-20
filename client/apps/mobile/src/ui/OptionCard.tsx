import { ActivityIndicator, Pressable, StyleSheet, View } from "react-native";
import { Text } from "./Text";
import { MONO, useTheme } from "../theme";
import { Icon } from "./Icon";
import type { IconName } from "./icons";

/**
 * A large choice (the mock's `.bigopt`): an icon tile, a title and a line
 * under it, and a chevron (or a spinner while it works). Add, the Welcome's
 * options and the servers found on the network use it.
 */
export function OptionCard(props: {
  title: string;
  hint: string;
  onPress: () => void;
  /** The icon in the tile; none leaves the tile out. */
  icon?: IconName;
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
      accessibilityState={props.busy ? { disabled: true, busy: true } : { disabled: !!off }}
      disabled={off}
      onPress={props.onPress}
      style={({ pressed }) => [
        styles.card,
        {
          borderColor: colors.line,
          backgroundColor: pressed ? colors.surface : colors.sheet2,
          opacity: props.disabled ? 0.5 : 1,
          transform: [{ scale: pressed ? 0.98 : 1 }],
        },
      ]}
    >
      {props.icon ? (
        <View style={[styles.tile, { backgroundColor: colors.sheet, borderColor: colors.line }]}>
          <Icon name={props.icon} size={22} color={colors.text} />
        </View>
      ) : null}
      <View style={styles.text}>
        <View style={styles.top}>
          <Text style={[styles.title, { color: colors.text }]}>{props.title}</Text>
          {props.badge ? <Text style={[styles.badge, { color: colors.muted, borderColor: colors.line }]}>{props.badge}</Text> : null}
        </View>
        <Text style={[styles.hint, { color: colors.text2 }]}>{props.hint}</Text>
      </View>
      {props.busy ? <ActivityIndicator color={colors.muted} /> : <Icon name="chev" size={18} color={colors.lineStrong} />}
    </Pressable>
  );
}

const styles = StyleSheet.create({
  card: { flexDirection: "row", alignItems: "center", gap: 14, minHeight: 64, borderWidth: 1, borderRadius: 16, padding: 14 },
  tile: { width: 44, height: 44, borderRadius: 12, borderWidth: 1, alignItems: "center", justifyContent: "center" },
  text: { flex: 1 },
  top: { flexDirection: "row", alignItems: "center", gap: 8 },
  title: { fontFamily: MONO, fontSize: 16, lineHeight: 24, fontWeight: "600", flexShrink: 1 },
  badge: { fontFamily: MONO, fontSize: 11, borderWidth: 1, borderRadius: 4, paddingHorizontal: 6, paddingVertical: 1 },
  hint: { fontFamily: MONO, fontSize: 13.5, lineHeight: 19, marginTop: 2 },
});
