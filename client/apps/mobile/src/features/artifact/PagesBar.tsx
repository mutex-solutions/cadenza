/** The bar over a paged version: Contents, which page is on screen, and the arrows. It stays put while the page scrolls. */
import { Pressable, StyleSheet, View } from "react-native";
import { MONO, useTheme } from "../../theme";
import { Text } from "../../ui/Text";
import type { PagesNav } from "./usePostPages";

export function PagesBar({ nav }: { nav: PagesNav | null }) {
  const { colors } = useTheme();
  if (!nav) return null;
  const button = (text: string, label: string, onPress: () => void, off = false, open?: boolean) => (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={label}
      accessibilityState={{ disabled: off, ...(open === undefined ? {} : { expanded: open }) }}
      disabled={off}
      onPress={onPress}
      style={({ pressed }) => [
        styles.button,
        { borderColor: colors.line, backgroundColor: open ? colors.text : pressed ? colors.surface : colors.bg, opacity: off ? 0.4 : 1 },
      ]}
    >
      <Text style={[styles.text, { color: open ? colors.bg : colors.text }]}>{text}</Text>
    </Pressable>
  );
  return (
    <View testID="pages-bar" style={[styles.bar, { borderBottomColor: colors.line }]}>
      {button("Contents", "Contents", () => nav.press("contents"), false, nav.contents)}
      <View style={styles.fill} />
      {nav.count > 1 ? (
        <>
          <Text
            accessibilityLabel={`Page ${nav.index + 1} of ${nav.count}`}
            style={[styles.text, styles.position, { color: colors.muted }]}
          >
            {nav.index + 1} of {nav.count}
          </Text>
          {button("‹", "Previous page", () => nav.press("previous"), nav.contents || nav.index === 0)}
          {button("›", "Next page", () => nav.press("next"), nav.contents || nav.index === nav.count - 1)}
        </>
      ) : null}
    </View>
  );
}

const styles = StyleSheet.create({
  bar: {
    flexDirection: "row",
    alignItems: "center",
    gap: 4,
    paddingHorizontal: 16,
    paddingVertical: 6,
    borderBottomWidth: StyleSheet.hairlineWidth,
  },
  fill: { flex: 1 },
  position: { flexShrink: 1, textAlign: "center" },
  button: {
    minWidth: 44,
    minHeight: 44,
    alignItems: "center",
    justifyContent: "center",
    paddingHorizontal: 8,
    borderWidth: 1,
    borderRadius: 10,
  },
  text: { fontFamily: MONO, fontSize: 14 },
});
