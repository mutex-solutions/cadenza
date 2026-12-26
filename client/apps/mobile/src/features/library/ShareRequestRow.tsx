import { Pressable, StyleSheet, View } from "react-native";
import { Text } from "../../ui/Text";
import { sharedLine, shortAgo } from "@cadenza/app-state";
import type { SharedItem } from "@cadenza/app-transport/api";
import { MONO, useTheme } from "../../theme";

/** A share request as one compact row at the top of the library; tapping it opens the request. */
export function ShareRequestRow(props: { item: SharedItem; sourceName?: string; first: boolean; last: boolean; onOpen: () => void }) {
  const { colors } = useTheme();
  const { item } = props;
  const line = sharedLine(item);
  const { handle, server } = item.from;
  const sender = [handle ? `@${handle} on ${server}` : server, props.sourceName].filter(Boolean).join(" · ");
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
        accessibilityLabel={`${line}, ${sender}`}
        onPress={props.onOpen}
        style={({ pressed }) => [styles.row, { backgroundColor: pressed ? colors.sheet2 : "transparent" }]}
      >
        <Text numberOfLines={2} style={[styles.title, { color: colors.text }]}>
          {line}
        </Text>
        <Text style={[styles.kind, { color: colors.muted }]}>
          {sender} · {shortAgo(item.created_at)}
        </Text>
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
});
