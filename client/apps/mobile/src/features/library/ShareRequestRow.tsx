import { Pressable, StyleSheet, View } from "react-native";
import { Text } from "../../ui/Text";
import { sharedLine, shortAgo } from "@cadenza/app-state";
import type { SharedItem } from "@cadenza/app-transport/api";
import { MONO, useTheme } from "../../theme";
import { Icon } from "../../ui/Icon";

/**
 * A share request as one compact row at the top of the library (UP-15): who
 * wants to share what kind of thing, flagged "Wants to share with you" like
 * the mock's row; tapping it opens the request.
 */
export function ShareRequestRow(props: { item: SharedItem; sourceName?: string; first: boolean; last: boolean; onOpen: () => void }) {
  const { colors } = useTheme();
  const { item } = props;
  const line = sharedLine(item);
  return (
    <View
      style={[
        styles.frame,
        { borderColor: colors.lineStrong, backgroundColor: colors.sheet },
        props.first && styles.top,
        props.last && styles.bottom,
        !props.last && { borderBottomWidth: 1, borderBottomColor: colors.line },
      ]}
    >
      <Pressable
        testID={`share-row-${item.id}`}
        accessibilityRole="button"
        accessibilityLabel={`${line}, @${item.from.handle} on ${item.from.server}, wants to share with you`}
        onPress={props.onOpen}
        style={({ pressed }) => [styles.row, { backgroundColor: pressed ? colors.sheet2 : "transparent" }]}
      >
        <Text numberOfLines={2} style={[styles.title, { color: colors.text }]}>
          {line}
        </Text>
        <Text numberOfLines={1} style={[styles.kind, { color: colors.muted }]}>
          {[`@${item.from.handle} on ${item.from.server}`, props.sourceName].filter(Boolean).join(" · ")}
        </Text>
        <View style={styles.meta}>
          <Icon name="users" size={15} color={colors.accentInk} />
          <Text style={[styles.flag, { color: colors.accentInk }]}>Wants to share with you</Text>
          <Text style={[styles.when, { color: colors.muted }]}>{shortAgo(item.created_at)}</Text>
        </View>
      </Pressable>
    </View>
  );
}

const styles = StyleSheet.create({
  frame: { marginHorizontal: 16, borderLeftWidth: 1, borderRightWidth: 1, overflow: "hidden" },
  top: { borderTopWidth: 1, borderTopLeftRadius: 4, borderTopRightRadius: 4 },
  bottom: { borderBottomWidth: 1, borderBottomLeftRadius: 4, borderBottomRightRadius: 4 },
  row: { padding: 14 },
  title: { fontFamily: MONO, fontSize: 14.5, lineHeight: 21, fontWeight: "600" },
  kind: { fontFamily: MONO, fontSize: 13, lineHeight: 20 },
  meta: { flexDirection: "row", alignItems: "center", gap: 5, marginTop: 3 },
  flag: { fontFamily: MONO, fontSize: 13, lineHeight: 18, fontWeight: "600" },
  when: { fontFamily: MONO, fontSize: 12, marginLeft: 5 },
});
