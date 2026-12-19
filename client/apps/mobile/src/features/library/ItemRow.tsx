import { memo } from "react";
import { Pressable, StyleSheet, Text, View } from "react-native";
import { kindText, rowAccessibleLabel, rowStatus, timeAgo } from "@cadenza/app-state";
import type { LibraryItem } from "@cadenza/app-transport/api";
import { MONO, useTheme } from "../../theme";

/**
 * One artifact in the library (plan §5.1): title, what it is, what it needs
 * or its status, and when; the source name where the heading doesn't say
 * it. Tap opens it; long-press opens its menu (§5.3).
 */
export const ItemRow = memo(function ItemRow(props: {
  item: LibraryItem;
  showAgent: boolean;
  sourceName?: string;
  selected?: boolean;
  now: number;
  onOpen: (item: LibraryItem) => void;
  onMenu: (item: LibraryItem) => void;
}) {
  const { colors } = useTheme();
  const { item } = props;
  const status = rowStatus(item, { showAgent: props.showAgent });
  const when = [timeAgo(item.updated_at, props.now), props.sourceName].filter(Boolean).join(" · ");
  return (
    <Pressable
      testID={`row-${item.id}`}
      accessibilityRole="button"
      accessibilityLabel={rowAccessibleLabel(item, status, props.now)}
      accessibilityHint="Long-press for more"
      accessibilityState={{ selected: !!props.selected }}
      accessibilityActions={[{ name: "longpress", label: "More" }]}
      onAccessibilityAction={(e) => e.nativeEvent.actionName === "longpress" && props.onMenu(item)}
      onPress={() => props.onOpen(item)}
      onLongPress={() => props.onMenu(item)}
      style={({ pressed }) => [
        styles.row,
        { borderBottomColor: colors.line, backgroundColor: props.selected ? colors.accentSoft : pressed ? colors.surface : colors.sheet },
      ]}
    >
      <View style={styles.text}>
        <Text numberOfLines={2} style={[styles.title, { color: colors.text }]}>
          {item.starred ? "★ " : ""}
          {item.title || "Untitled"}
        </Text>
        <Text numberOfLines={1} style={[styles.kind, { color: colors.text2 }]}>
          {kindText(item)}
        </Text>
        <Text numberOfLines={1} style={styles.meta}>
          <Text style={{ color: status.needsYou ? colors.accentInk : colors.muted, fontWeight: status.needsYou ? "700" : "400" }}>
            {status.text}
          </Text>
          <Text style={{ color: colors.muted }}>{(status.text ? " " : "") + when}</Text>
        </Text>
      </View>
    </Pressable>
  );
});

const styles = StyleSheet.create({
  row: { paddingHorizontal: 14, paddingVertical: 12, borderBottomWidth: StyleSheet.hairlineWidth, minHeight: 72 },
  text: { gap: 2 },
  title: { fontFamily: MONO, fontSize: 15, fontWeight: "700" },
  kind: { fontFamily: MONO, fontSize: 13 },
  meta: { fontFamily: MONO, fontSize: 13 },
});
