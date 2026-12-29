import { Pressable, StyleSheet, View } from "react-native";
import { Text } from "../../ui/Text";
import { MONO, useTheme } from "../../theme";
import { useTitleFocus } from "../../ui/useTitleFocus";
import { Icon } from "../../ui/Icon";

/** Larger than this the bar takes the room of what is under it, and its title breaks inside words. As on the settings pages. */
const MAX_SCALE = 1.55;

/** The bar of a pushed screen: Back and the screen's name. */
export function ScreenBar(props: { title: string; onBack: () => void; backLabel?: string }) {
  const { colors } = useTheme();
  const heading = useTitleFocus(props.title);
  const back = props.backLabel ?? "Back";
  return (
    <View style={[styles.bar, { borderBottomColor: colors.line }]}>
      <Pressable
        testID="back"
        accessibilityRole="button"
        accessibilityLabel={props.backLabel ? `Back to ${props.backLabel}` : "Back"}
        onPress={props.onBack}
        style={({ pressed }) => [styles.back, { transform: [{ scale: pressed ? 0.96 : 1 }] }]}
      >
        <Icon name="back" size={26} color={colors.text} />
        <Text maxFontSizeMultiplier={MAX_SCALE} style={[styles.text, { color: colors.text }]}>
          {back}
        </Text>
      </Pressable>
      {props.title ? (
        <Text ref={heading} accessibilityRole="header" maxFontSizeMultiplier={MAX_SCALE} style={[styles.title, { color: colors.text }]}>
          {props.title}
        </Text>
      ) : null}
    </View>
  );
}

const styles = StyleSheet.create({
  bar: { flexDirection: "row", alignItems: "center", minHeight: 48, borderBottomWidth: StyleSheet.hairlineWidth, paddingHorizontal: 8 },
  back: { flexDirection: "row", alignItems: "center", gap: 2, minHeight: 44, paddingLeft: 2, paddingRight: 10, flexShrink: 0 },
  text: { fontFamily: MONO, fontSize: 16 },
  // Shrinks and wraps beside Back: a long name (Sign in to cadenza.mutex.solutions) on a Fold cover with large text.
  title: { fontFamily: MONO, fontSize: 16, fontWeight: "600", marginLeft: 8, marginRight: 10, paddingVertical: 8, flexShrink: 1 },
});
