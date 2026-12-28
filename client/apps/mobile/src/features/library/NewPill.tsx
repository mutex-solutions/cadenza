import { useContext } from "react";
import { Pressable, StyleSheet, useWindowDimensions } from "react-native";
import { libraryNews } from "@cadenza/strings/libraryNews";
import { useSpokenOnIOS } from "../../ui/spoken";
import { Text, TypeContext } from "../../ui/Text";
import { MONO, useTheme } from "../../theme";
import { Icon } from "../../ui/Icon";

/**
 * "2 new, 1 update · Show": artifacts that arrived or changed wait behind it, so the rows you are reading stay where they
 * are. It stands beside the title; with text too large for both, at the bottom, `above` what covers the list there. */
export function NewPill(props: { fresh?: number; changed?: number; onPress: () => void; above?: number }) {
  const { colors } = useTheme();
  const { width, fontScale } = useWindowDimensions();
  const scale = fontScale * useContext(TypeContext).scale;
  const { fresh = 0, changed = 0 } = props;
  const count = fresh + changed;
  // The title, the button and its words, at the usual size.
  const fits = (words: string) => 32 + (180 + 8.6 * words.length) * scale <= width;
  const both = libraryNews.count(fresh, changed) + libraryNews.show;
  const words = fresh && changed && !fits(both) ? libraryNews.changes(count) + libraryNews.show : both;
  const beside = fits(words);
  useSpokenOnIOS(count ? libraryNews.said(fresh, changed) : null);
  if (!count) return null;
  return (
    <Pressable
      testID="new-pill"
      accessibilityRole="button"
      accessibilityLabel={libraryNews.label(fresh, changed)}
      accessibilityLiveRegion="polite"
      onPress={props.onPress}
      style={[styles.pill, beside ? styles.top : { bottom: 16 + (props.above ?? 0) }, { backgroundColor: colors.ink }]}
    >
      <Icon name="up" size={16} color={colors.onInk} />
      <Text style={[styles.text, { color: colors.onInk }]}>{words}</Text>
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
