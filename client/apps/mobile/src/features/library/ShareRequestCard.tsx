import { useState } from "react";
import { Pressable, StyleSheet, View } from "react-native";
import { Text } from "../../ui/Text";
import { looksLikeWarning, sharedLine, timeAgo, usedBeforeLine, wasLine } from "@cadenza/app-state";
import type { SharedItem } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { errorText } from "../../context";
import { MONO, SANS, useTheme } from "../../theme";
import { Button } from "../../ui/Button";
import { Icon } from "../../ui/Icon";
import { SeenAs } from "../names/SeenAs";
import { sendAs, useNameLine } from "../names/useNameLine";
import type { ShareActions } from "./useShareRequests";
import { LiveText } from "../../ui/spoken";

/** A share request in a sheet: who sent what kind of thing; the title only after Show title, never the content. */
export function ShareRequestCard(props: { item: SharedItem; sourceName?: string; actions: ShareActions; onDone?: () => void }) {
  const { colors } = useTheme();
  const { item, actions } = props;
  const [title, setTitle] = useState<string>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const { from } = item;
  const warnings = [looksLikeWarning(from), usedBeforeLine(from)].filter(Boolean);
  const first = (from.name || from.handle || "them").split(" ")[0];
  const line = useNameLine(actions.client);

  /** f says whether it is done; the card stays when not. */
  async function run(f: () => Promise<boolean>) {
    setBusy(true);
    setError("");
    try {
      if (await f()) props.onDone?.();
    } catch (err) {
      setError(errorText(err));
    } finally {
      setBusy(false);
    }
  }
  const refuse = (decision: string) =>
    void run(async () => {
      await actions.decide(item, decision, title);
      return true;
    });
  const accept = (decision: string) =>
    void run(() => sendAs(line, ({ as }) => (as ? actions.decide(item, decision, title, as) : actions.decide(item, decision, title))));
  const showTitle = () =>
    void run(async () => {
      setTitle(await actions.title(item.id));
      return false;
    });

  return (
    <View testID={`share-request-${item.id}`} style={[styles.card, { backgroundColor: colors.accentSoft, borderLeftColor: colors.accent }]}>
      <View style={styles.who}>
        <Icon name="users" size={15} color={colors.accentInk} />
        <Text style={[styles.whoText, { color: colors.accentInk }]}>
          {S.sharing.request}
          {props.sourceName ? <Text style={{ color: colors.mutedOnFill }}> · {props.sourceName}</Text> : null}
        </Text>
        <Text style={[styles.when, { color: colors.mutedOnFill }]}>{timeAgo(item.created_at)}</Text>
      </View>
      <Text style={[styles.q, { color: colors.text }]}>{sharedLine(item, title)}</Text>
      <Text style={[styles.small, { color: colors.text2 }]}>
        {from.handle ? [`@${from.handle} on ${from.server}`, wasLine(from)].filter(Boolean).join(" · ") : S.names.noName}
      </Text>
      {warnings.map((w) => (
        <Text key={w} style={[styles.small, { color: colors.danger }]}>
          {w}
        </Text>
      ))}
      <Text style={[styles.small, { color: colors.mutedOnFill }]}>{S.sharing.requestsHint}</Text>
      {title === undefined ? (
        <Pressable accessibilityRole="button" onPress={showTitle} disabled={busy} style={styles.link}>
          <Text style={[styles.linkText, { color: colors.accentInk }]}>{S.sharing.showTitle}</Text>
        </Pressable>
      ) : null}
      <SeenAs line={line} where="accept" busy={busy} />
      {error ? <LiveText style={[styles.small, { color: colors.danger }]}>{error}</LiveText> : null}
      <View style={styles.row}>
        <Button title={S.sharing.decline} size="small" grow disabled={busy} onPress={() => refuse("decline")} />
        <Button title={S.sharing.acceptOnce} kind="primary" size="small" grow disabled={busy} onPress={() => accept("once")} />
      </View>
      <Button
        title={`${S.sharing.acceptAlways} from ${first}`}
        accessibilityLabel={S.sharing.acceptAlways}
        size="small"
        disabled={busy}
        onPress={() => accept("always")}
      />
      <Pressable accessibilityRole="button" onPress={() => refuse("block")} disabled={busy} style={styles.link}>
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
  row: { flexDirection: "row", flexWrap: "wrap", gap: 10 },
  link: { minHeight: 44, justifyContent: "center", alignSelf: "flex-start" },
  linkText: { fontFamily: MONO, fontSize: 13, fontWeight: "600" },
});
