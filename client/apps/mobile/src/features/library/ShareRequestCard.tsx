import { useState } from "react";
import { Pressable, StyleSheet, View } from "react-native";
import { Text } from "../../ui/Text";
import { looksLikeWarning, sharedLine, timeAgo } from "@cadenza/app-state";
import type { SharedItem } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { errorText } from "../../context";
import { MONO, SANS, useTheme } from "../../theme";
import { Button } from "../../ui/Button";
import { Icon } from "../../ui/Icon";
import type { ShareActions } from "./useShareRequests";

/**
 * A share request (R60–R61, the mock's `.ask.share-req`), shown in a sheet
 * from its row in the library: who sent it, with their handle and server,
 * and what kind of thing; the title only after Show title, never the
 * content. Decline, Accept this time, Always accept, and Block and report.
 */
export function ShareRequestCard(props: { item: SharedItem; sourceName?: string; actions: ShareActions; onDone?: () => void }) {
  const { colors } = useTheme();
  const { item, actions } = props;
  const [title, setTitle] = useState<string>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const warning = looksLikeWarning(item.from);
  const first = (item.from.name || item.from.handle).split(" ")[0];

  async function run(f: () => Promise<void>, done?: boolean) {
    setBusy(true);
    setError("");
    try {
      await f();
      if (done) props.onDone?.();
    } catch (err) {
      setError(errorText(err));
    } finally {
      setBusy(false);
    }
  }
  const answer = (decision: string) => void run(() => actions.decide(item, decision, title), true);
  const showTitle = () =>
    void run(async () => {
      setTitle(await actions.title(item.id));
    });

  return (
    <View testID={`share-request-${item.id}`} style={[styles.card, { backgroundColor: colors.accentSoft, borderLeftColor: colors.accent }]}>
      <View style={styles.who}>
        <Icon name="users" size={15} color={colors.accentInk} />
        <Text style={[styles.whoText, { color: colors.accentInk }]}>
          {S.sharing.request}
          {props.sourceName ? <Text style={{ color: colors.muted }}> · {props.sourceName}</Text> : null}
        </Text>
        <Text style={[styles.when, { color: colors.muted }]}>{timeAgo(item.created_at)}</Text>
      </View>
      <Text style={[styles.q, { color: colors.text }]}>{sharedLine(item, title)}</Text>
      <Text style={[styles.small, { color: colors.text2 }]}>
        @{item.from.handle} on {item.from.server}
      </Text>
      {warning ? <Text style={[styles.small, { color: colors.danger }]}>{warning}</Text> : null}
      <Text style={[styles.small, { color: colors.muted }]}>{S.sharing.requestsHint}</Text>
      {title === undefined ? (
        <Pressable accessibilityRole="button" onPress={showTitle} disabled={busy} style={styles.link}>
          <Text style={[styles.linkText, { color: colors.accentInk }]}>{S.sharing.showTitle}</Text>
        </Pressable>
      ) : null}
      {error ? <Text style={[styles.small, { color: colors.danger }]}>{error}</Text> : null}
      <Button
        title={`${S.sharing.acceptAlways} from ${first}`}
        accessibilityLabel={S.sharing.acceptAlways}
        kind="primary"
        size="small"
        disabled={busy}
        onPress={() => answer("always")}
      />
      <View style={styles.row}>
        <Button title={S.sharing.decline} size="small" grow disabled={busy} onPress={() => answer("decline")} />
        <Button title={S.sharing.acceptOnce} size="small" grow disabled={busy} onPress={() => answer("once")} />
      </View>
      <Pressable accessibilityRole="button" onPress={() => answer("block")} disabled={busy} style={styles.link}>
        <Text style={[styles.linkText, { color: colors.danger }]}>{S.sharing.block}</Text>
      </Pressable>
    </View>
  );
}

const styles = StyleSheet.create({
  card: {
    borderLeftWidth: 2.5,
    borderTopRightRadius: 14,
    borderBottomRightRadius: 14,
    paddingTop: 14,
    paddingHorizontal: 16,
    paddingBottom: 8,
    gap: 10,
  },
  who: { flexDirection: "row", alignItems: "center", gap: 6 },
  whoText: { fontFamily: MONO, fontSize: 13, fontWeight: "600", flex: 1 },
  when: { fontFamily: MONO, fontSize: 12 },
  q: { fontFamily: SANS, fontSize: 19, lineHeight: 27, fontWeight: "500" },
  small: { fontFamily: MONO, fontSize: 13, lineHeight: 19 },
  row: { flexDirection: "row", gap: 10 },
  link: { minHeight: 44, justifyContent: "center", alignSelf: "flex-start" },
  linkText: { fontFamily: MONO, fontSize: 13, fontWeight: "600" },
});
