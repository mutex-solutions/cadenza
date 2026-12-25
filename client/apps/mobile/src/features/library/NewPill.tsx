import { Pressable, StyleSheet } from "react-native";
import { S } from "@cadenza/strings";
import { useSpokenOnIOS } from "../../ui/spoken";
import { Text } from "../../ui/Text";
import { MONO, useTheme } from "../../theme";
import { Icon } from "../../ui/Icon";

/** "3 new · Show": artifacts that arrived wait behind it, so the rows you are reading stay where they are. */
export function NewPill(props: { count: number; onPress: () => void }) {
  const { colors } = useTheme();
  useSpokenOnIOS(props.count ? S.library.newArtifacts(props.count) : null);
  if (!props.count) return null;
  return (
    <Pressable
      testID="new-pill"
      accessibilityRole="button"
      accessibilityLabel={S.library.newShowLabel(props.count)}
      accessibilityLiveRegion="polite"
      onPress={props.onPress}
      style={[styles.pill, { backgroundColor: colors.ink }]}
    >
      <Icon name="up" size={16} color={colors.onInk} />
      <Text style={[styles.text, { color: colors.onInk }]}>{S.library.newShow(props.count)}</Text>
    </Pressable>
  );
}

const styles = StyleSheet.create({
  pill: {
    position: "absolute",
    alignSelf: "center",
    top: 12,
    flexDirection: "row",
    alignItems: "center",
    gap: 6,
    minHeight: 44,
    paddingHorizontal: 14,
    paddingVertical: 8,
    borderRadius: 22,
    shadowColor: "#000",
    shadowOpacity: 0.18,
    shadowRadius: 20,
    shadowOffset: { width: 0, height: 8 },
    elevation: 6,
  },
  text: { fontFamily: MONO, fontSize: 14, fontWeight: "600" },
});
