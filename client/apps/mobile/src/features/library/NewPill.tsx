import { useContext } from "react";
import { Pressable, StyleSheet, useWindowDimensions } from "react-native";
import { S } from "@cadenza/strings";
import { useSpokenOnIOS } from "../../ui/spoken";
import { Text, TypeContext } from "../../ui/Text";
import { MONO, useTheme } from "../../theme";
import { Icon } from "../../ui/Icon";

/**
 * "3 new · Show": artifacts that arrived wait behind it, so the rows you are reading stay where they
 * are. It stands beside the title; with text too large for both, at the bottom, `above` what covers the list there. */
export function NewPill(props: { count: number; onPress: () => void; above?: number }) {
  const { colors } = useTheme();
  const { width, fontScale } = useWindowDimensions();
  // The title, a count of three digits and the button, at the usual size.
  const beside = 32 + 300 * fontScale * useContext(TypeContext).scale <= width;
  useSpokenOnIOS(props.count ? S.library.newArtifacts(props.count) : null);
  if (!props.count) return null;
  return (
    <Pressable
      testID="new-pill"
      accessibilityRole="button"
      accessibilityLabel={S.library.newShowLabel(props.count)}
      accessibilityLiveRegion="polite"
      onPress={props.onPress}
      style={[styles.pill, beside ? styles.top : { bottom: 16 + (props.above ?? 0) }, { backgroundColor: colors.ink }]}
    >
      <Icon name="up" size={16} color={colors.onInk} />
      <Text style={[styles.text, { color: colors.onInk }]}>{S.library.newShow(props.count)}</Text>
    </Pressable>
  );
}

const styles = StyleSheet.create({
  top: { top: 2 },
  pill: {
    position: "absolute",
    right: 16,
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
