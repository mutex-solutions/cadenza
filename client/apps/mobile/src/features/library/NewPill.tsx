import { useEffect, useRef, useState } from "react";
import { Pressable, StyleSheet } from "react-native";
import { arrivals } from "@cadenza/app-state";
import type { LibraryItem } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { Text } from "../../ui/Text";
import { MONO, useTheme } from "../../theme";
import { Icon } from "../../ui/Icon";

/** How far down the list counts as scrolled away from the top. */
const SCROLLED = 120;

/**
 * New artifacts arriving while you're scrolled down. The count stays until you're back at the top or tap the pill,
 * so a row that arrives while you read is never missed. While the list is settling (a search or a filter loading),
 * the rows it brings are what you asked for, not arrivals.
 * @internal Exported for its tests.
 */
export function useNewItems(items: readonly LibraryItem[], offset: number, settling = false): { count: number; clear: () => void } {
  const seen = useRef<{ ids: Set<string>; newest: number } | null>(null);
  const [count, setCount] = useState(0);
  useEffect(() => {
    const prev = seen.current;
    const newest = items.reduce((m, it) => Math.max(m, it.updated_at), prev?.newest ?? 0);
    if (!prev) {
      if (items.length) seen.current = { ids: new Set(items.map((it) => it.id)), newest };
      return;
    }
    const added = arrivals(prev.ids, prev.newest, items);
    for (const it of items) prev.ids.add(it.id);
    prev.newest = newest;
    if (settling) setCount(0);
    else if (added.length && offset > SCROLLED) setCount((n) => n + added.length);
  }, [items, offset, settling]);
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
      <Icon name="up" size={16} color={colors.onInk} />
      <Text style={[styles.text, { color: colors.onInk }]}>{S.library.newArtifacts(props.count)}</Text>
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
