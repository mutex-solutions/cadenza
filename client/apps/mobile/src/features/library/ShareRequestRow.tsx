import { Pressable, StyleSheet, View } from "react-native";
import { Text } from "../../ui/Text";
import { Title } from "../../ui/Title";
import { invitationWords, sharedLine, shortAgo } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import type { SharedItem } from "@cadenza/app-transport/api";
import { MONO, useTheme } from "../../theme";
import { onHold } from "../../ui/hold";

/** A share request as one compact row at the top of the library; tapping or holding it opens the request with its answers. */
export function ShareRequestRow(props: { item: SharedItem; sourceName?: string; first: boolean; last: boolean; onOpen: () => void }) {
  const { colors } = useTheme();
  const { item } = props;
  const invited = item.what === "original";
  const line = invited ? invitationWords(item).title : sharedLine(item);
  // The title says already that they want to share; an invitation adds what you may do.
  const may = invited ? (item.role === "edit" ? S.member.edit : S.member.view) : undefined;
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
        accessibilityLabel={[line, sender, may?.toLowerCase()].filter(Boolean).join(", ")}
        onPress={props.onOpen}
        {...onHold(props.onOpen)}
        style={({ pressed }) => [styles.row, { backgroundColor: pressed ? colors.sheet2 : "transparent" }]}
      >
        <Title numberOfLines={invited ? undefined : 2} style={[styles.title, { color: colors.text }]}>
          {line}
        </Title>
        {may ? <Text style={[styles.kind, { color: colors.text2 }]}>{may}</Text> : null}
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
