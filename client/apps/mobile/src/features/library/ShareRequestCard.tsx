import { useState } from "react";
import { Pressable, StyleSheet, Text, View } from "react-native";
import { looksLikeWarning, sharedLine } from "@cadenza/app-state";
import type { SharedItem } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { errorText } from "../../context";
import { MONO, useTheme } from "../../theme";
import { Button } from "../../ui/Button";
import type { ShareActions } from "./useShareRequests";

const ANSWERS: [decision: string, label: string, kind: "primary" | "plain" | "danger"][] = [
  ["decline", S.sharing.decline, "plain"],
  ["once", S.sharing.acceptOnce, "plain"],
  ["always", S.sharing.acceptAlways, "primary"],
];

/**
 * A share request at the top of the library (R60–R61): who sent it, with
 * their handle and server, and what kind of thing; the title only after
 * Show title, never the content. Decline, Accept this time, Always accept,
 * and Block and report.
 */
export function ShareRequestCard(props: { item: SharedItem; sourceName?: string; actions: ShareActions }) {
  const { colors } = useTheme();
  const { item, actions } = props;
  const [title, setTitle] = useState<string>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const warning = looksLikeWarning(item.from);

  async function run(f: () => Promise<void>) {
    setBusy(true);
    setError("");
    try {
      await f();
    } catch (err) {
      setError(errorText(err));
    } finally {
      setBusy(false);
    }
  }
  const answer = (decision: string) => void run(() => actions.decide(item, decision, title));
  const showTitle = () =>
    void run(async () => {
      setTitle(await actions.title(item.id));
    });

  return (
    <View testID={`share-request-${item.id}`} style={[styles.card, { backgroundColor: colors.accentSoft, borderLeftColor: colors.accent }]}>
      <Text style={[styles.head, { color: colors.accentInk }]}>
        {S.sharing.request}
        {props.sourceName ? <Text style={{ color: colors.muted }}> · {props.sourceName}</Text> : null}
      </Text>
      <Text style={[styles.body, { color: colors.text }]}>{sharedLine(item, title)}</Text>
      <Text style={[styles.small, { color: colors.muted }]}>
        @{item.from.handle} on {item.from.server}
      </Text>
      {warning ? <Text style={[styles.small, { color: colors.danger }]}>{warning}</Text> : null}
      <Text style={[styles.small, { color: colors.muted }]}>{S.sharing.requestsHint}</Text>
      {error ? <Text style={[styles.small, { color: colors.danger }]}>{error}</Text> : null}
      <View style={styles.actions}>
        {ANSWERS.map(([d, label, kind]) => (
          <Button key={d} title={label} kind={kind} disabled={busy} onPress={() => answer(d)} />
        ))}
      </View>
      <View style={styles.more}>
        {title === undefined ? (
          <Pressable accessibilityRole="button" onPress={showTitle} disabled={busy} style={styles.link}>
            <Text style={[styles.linkText, { color: colors.accentInk }]}>{S.sharing.showTitle}</Text>
          </Pressable>
        ) : null}
        <Pressable accessibilityRole="button" onPress={() => answer("block")} disabled={busy} style={styles.link}>
          <Text style={[styles.linkText, { color: colors.danger }]}>{S.sharing.block}</Text>
        </Pressable>
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  card: { borderLeftWidth: 2, borderRadius: 6, padding: 14, gap: 6, marginHorizontal: 14, marginVertical: 6 },
  head: { fontFamily: MONO, fontSize: 13, fontWeight: "700" },
  body: { fontFamily: MONO, fontSize: 15, lineHeight: 21 },
  small: { fontFamily: MONO, fontSize: 12 },
  actions: { flexDirection: "row", gap: 8, justifyContent: "flex-end", flexWrap: "wrap", marginTop: 4 },
  more: { flexDirection: "row", gap: 16, justifyContent: "center" },
  link: { minHeight: 44, justifyContent: "center" },
  linkText: { fontFamily: MONO, fontSize: 13 },
});
