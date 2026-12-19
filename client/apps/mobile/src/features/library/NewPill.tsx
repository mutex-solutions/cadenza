import { useEffect, useRef, useState } from "react";
import { Pressable, StyleSheet } from "react-native";
import { Text } from "../../ui/Text";
import { MONO, useTheme } from "../../theme";
import { Icon } from "../../ui/Icon";

/** How far down the list counts as scrolled away from the top (the mock's 120 px). */
const SCROLLED = 120;
/** How long the pill stays. */
const SHOW_MS = 5000;

/**
 * New artifacts arriving while you're scrolled down (the mock's `#newpill`):
 * how many, from the ids at the top of the list; it hides after 5 s or when
 * you're back at the top.
 * @internal Exported for its tests.
 */
export function useNewItems(ids: readonly string[], offset: number): { count: number; clear: () => void } {
  const seen = useRef<Set<string> | null>(null);
  const [count, setCount] = useState(0);
  useEffect(() => {
    if (!seen.current) {
      seen.current = new Set(ids);
      return;
    }
    const fresh = ids.filter((id) => !seen.current?.has(id));
    ids.forEach((id) => seen.current?.add(id));
    if (fresh.length && offset > SCROLLED) setCount((n) => n + fresh.length);
  }, [ids, offset]);
  useEffect(() => {
    if (!count) return;
    const t = setTimeout(() => setCount(0), SHOW_MS);
    return () => clearTimeout(t);
  }, [count]);
  useEffect(() => {
    if (offset <= SCROLLED) setCount(0);
  }, [offset]);
  return { count, clear: () => setCount(0) };
}

/** The pill: "↑ 2 new artifacts"; tap scrolls to the top. */
export function NewPill(props: { count: number; onPress: () => void }) {
  const { colors } = useTheme();
  if (!props.count) return null;
  return (
    <Pressable
      testID="new-pill"
      accessibilityRole="button"
      accessibilityLiveRegion="polite"
      onPress={props.onPress}
      style={[styles.pill, { backgroundColor: colors.ink }]}
    >
      <Icon name="down" size={16} color={colors.onInk} />
      <Text style={[styles.text, { color: colors.onInk }]}>
        {props.count} new {props.count === 1 ? "artifact" : "artifacts"}
      </Text>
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
    height: 44,
    paddingHorizontal: 14,
    borderRadius: 22,
    shadowColor: "#000",
    shadowOpacity: 0.18,
    shadowRadius: 20,
    shadowOffset: { width: 0, height: 8 },
    elevation: 6,
  },
  text: { fontFamily: MONO, fontSize: 14, fontWeight: "600" },
});
