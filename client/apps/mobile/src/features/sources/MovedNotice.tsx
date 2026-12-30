import { StyleSheet, View } from "react-native";
import type { Source } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { useShell } from "../../app/shell";
import { MONO, useTheme } from "../../theme";
import { Button } from "../../ui/Button";
import { LiveText } from "../../ui/spoken";
import { Text } from "../../ui/Text";

/** Says that a source's server moved to another host, and signs in there when the person wants to. */
export function MovedNotice({ source: s }: { source: Source }) {
  const { colors } = useTheme();
  const { sources, nav } = useShell();
  const to = sources.movedTo?.[s.id];
  if (!to) return null;
  const { host } = new URL(to);
  return (
    <View testID={`moved-${s.id}`} style={[styles.box, { backgroundColor: colors.sheet, borderColor: colors.line }]}>
      <LiveText style={[styles.title, { color: colors.text }]}>
        {sources.list && sources.list.length > 1 ? S.sources.oneMovedTo(s.name, host) : S.sources.movedTo(host)}
      </LiveText>
      <Text style={[styles.sub, { color: colors.muted }]}>{S.sources.movedHow}</Text>
      <View style={styles.actions}>
        <Button
          size="small"
          style={{ flexShrink: 1 }}
          kind="primary"
          title={S.sources.useAddress}
          onPress={() => nav({ type: "push", screen: { name: "add-source", url: s.url, trusted: true } })}
          testID={`use-address-${s.id}`}
        />
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  box: { marginTop: 12, padding: 14, borderWidth: StyleSheet.hairlineWidth, borderRadius: 16 },
  title: { fontFamily: MONO, fontSize: 15, lineHeight: 22, fontWeight: "600" },
  sub: { fontFamily: MONO, fontSize: 13, lineHeight: 19, marginTop: 2 },
  actions: { flexDirection: "row", marginTop: 12 },
});
